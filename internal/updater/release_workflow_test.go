package updater

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// These tests keep .github/workflows/release.yml in step with this package: the DMG it publishes
// must be the one DMGAssetName names, and it must pass Verify before it reaches a release. They
// also pin build.yml and the bundle scripts' identity constants (REL-01).

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile("../../" + rel)
	if err != nil {
		t.Fatalf("ReadFile %s: %v", rel, err)
	}
	return string(b)
}

func readWorkflow(t *testing.T) string {
	t.Helper()
	return readRepoFile(t, ".github/workflows/release.yml")
}

// before reports whether a occurs in s and b occurs after it.
func before(s, a, b string) bool {
	i := strings.Index(s, a)
	return i >= 0 && strings.Contains(s[i+len(a):], b)
}

const (
	cgoCFlags   = `CGO_CFLAGS: "-mmacosx-version-min=14.0"`
	cgoLDFlags  = `CGO_LDFLAGS: "-mmacosx-version-min=14.0"`
	releaseGate = "Release bundle is arm64-only with minos 14.0 (REL-01)"
	buildGate   = "Bundle is arm64-only with minos 14.0 (REL-01)"
	// v1.2.0's designated requirement (18.1-RESEARCH Gap 4). The office Mac's TCC grants are keyed
	// to it, so every release must keep it.
	v12DesignatedRequirement = `designated => identifier "app.portty.Portty" and anchor apple generic and certificate 1[field.1.2.840.113635.100.6.2.6] /* exists */ and certificate leaf[field.1.2.840.113635.100.6.1.13] /* exists */ and certificate leaf[subject.OU] = ` + TeamID
)

var jobKeyRE = regexp.MustCompile(`(?m)^  [A-Za-z0-9_-]+:\s*$`)

// job returns the text of one top-level job, from its key to the next job's key.
func job(t *testing.T, wf, name string) string {
	t.Helper()
	start := strings.Index(wf, "\n  "+name+":\n")
	if start < 0 {
		t.Fatalf("job %s not found", name)
	}
	rest := wf[start+1:]
	if loc := jobKeyRE.FindAllStringIndex(rest, 2); len(loc) == 2 {
		return rest[:loc[1][0]]
	}
	return rest
}

// step returns the text of the step named name, up to the next step.
func step(t *testing.T, j, name string) string {
	t.Helper()
	i := strings.Index(j, "- name: "+name+"\n")
	if i < 0 {
		t.Fatalf("step %q not found", name)
	}
	s := j[i+len("- name: "):]
	if k := strings.Index(s, "- name: "); k >= 0 {
		s = s[:k]
	}
	return s
}

// lines returns the step's lines without indentation, blank lines and comments. Compared as a whole
// they pin a step that must not be passed over: a condition, continue-on-error, another shell or a
// swallowed exit state is one line more or a different one.
func lines(s string) []string {
	var out []string
	for l := range strings.Lines(s) {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return out
}

// dmgSuffixes reads the single suffix list from release.yml's workflow-level env.
func dmgSuffixes(t *testing.T, wf string) []string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^env:\n  DMG_SUFFIXES: "([^"]+)"\n`).FindStringSubmatch(wf)
	if m == nil {
		t.Fatal("release.yml has no workflow-level env: DMG_SUFFIXES line")
	}
	return strings.Fields(m[1])
}

func TestReleaseWorkflow_DMGName(t *testing.T) {
	wf := readWorkflow(t)
	if !strings.Contains(wf, "tags:\n      - 'v*'") {
		t.Error("release.yml no longer triggers on v* tags")
	}
	create := step(t, job(t, wf, "sign-macos"), "Create and sign DMG")
	if !strings.Contains(create, `VERSION="${GITHUB_REF_NAME}"`) {
		t.Errorf("VERSION is not set from GITHUB_REF_NAME:\n%s", create)
	}
	// Every published name must be one the updater looks for, in the same order (universal first).
	var got []string
	for _, suffix := range dmgSuffixes(t, wf) {
		got = append(got, "portty-v1.2.3-"+suffix+".dmg")
	}
	if want := DMGAssetNames("1.2.3"); !slices.Equal(got, want) {
		t.Errorf("tag v1.2.3 publishes %q, the updater looks for %q", got, want)
	}
	for _, want := range []string{
		`for SUFFIX in $DMG_SUFFIXES; do`,
		`NAME="portty-${VERSION}-${SUFFIX}"`,
		// Verify requires the signing identifier to be the asset name without .dmg.
		`codesign --force --timestamp --identifier "${NAME}"`,
	} {
		if !strings.Contains(create, want) {
			t.Errorf("Create and sign DMG lacks %q:\n%s", want, create)
		}
	}
	if n := strings.Count(create, "hdiutil create"); n != 1 {
		t.Errorf("the image must be created once and copied, got %d hdiutil create", n)
	}
	// The universal name appears once, in DMG_SUFFIXES; no step spells a suffix after the version.
	if n := strings.Count(wf, "darwin-universal"); n != 1 {
		t.Errorf("release.yml names darwin-universal %d times, want once (DMG_SUFFIXES)", n)
	}
	if loc := regexp.MustCompile(`VERSION\}?-darwin-`).FindStringIndex(wf); loc != nil {
		t.Errorf("a step spells a DMG suffix after the version instead of looping DMG_SUFFIXES: %q", wf[loc[0]:loc[1]])
	}
}

func TestReleaseWorkflow_NotarizesAndStaplesDMG(t *testing.T) {
	j := job(t, readWorkflow(t), "sign-macos")
	verify := "- name: Verify DMG like the in-app updater\n"
	pos := 0
	for _, want := range []string{
		"- name: Create and sign DMG\n",
		`xcrun notarytool submit "$DMG" --keychain-profile "portty-notarize" --wait`,
		`xcrun stapler staple "$DMG"`,
		`xcrun stapler validate "$DMG"`,
		verify,
		"- name: Cleanup keychain\n",
		"- name: Upload signed DMG\n",
	} {
		i := strings.Index(j[pos:], want)
		if i < 0 {
			t.Fatalf("sign-macos lacks %q after offset %d (or it is out of order)", want, pos)
		}
		pos += i + len(want)
	}
	n := step(t, j, "Notarize and staple DMG")
	for _, want := range []string{`for SUFFIX in $DMG_SUFFIXES; do`, `DMG="build/bin/${NAME}.dmg"`} {
		if !strings.Contains(n, want) {
			t.Errorf("Notarize and staple DMG lacks %q:\n%s", want, n)
		}
	}
	v := step(t, j, strings.TrimSuffix(strings.TrimPrefix(verify, "- name: "), "\n"))
	for _, want := range []string{
		`codesign --verify --strict "$DMG"`,
		"codesign -dvv",
		"'TeamIdentifier=" + TeamID + "'",
		`for SUFFIX in $DMG_SUFFIXES; do`,
		`grep -qx "Identifier=${NAME}" <<< "$DVV"`,
		"spctl -a -t open --context context:primary-signature",
		"': accepted'",
		"'source=Notarized Developer ID'",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("verify step lacks %q:\n%s", want, v)
		}
	}
}

func TestReleaseWorkflow_PrereleaseFlag(t *testing.T) {
	up := lines(step(t, job(t, readWorkflow(t), "publish"), "Upload to GitHub Release"))
	for _, want := range []string{
		"draft: true", // a final tag too: published by hand, after its own file passed (REL-03)
		"prerelease: ${{ contains(github.ref_name, '-') }}",
	} {
		if !slices.Contains(up, want) {
			t.Errorf("publish step lacks the line %q (the updater skips drafts and prereleases):\n%s", want, strings.Join(up, "\n"))
		}
	}
}

// WR-02: the release pipeline runs the brand gate itself (a v* tag need not have passed build.yml)
// and checks the built binary, before it is tarred, for the VM-only fake update feed.
func TestReleaseWorkflow_VMOnlyFakesGated(t *testing.T) {
	wf := readWorkflow(t)
	if !strings.Contains(job(t, wf, "validate"), "run: bash tests/check-brand.sh") {
		t.Error("the validate job does not run tests/check-brand.sh")
	}
	b := job(t, wf, "build-macos")
	gate := "- name: Release binary carries no VM-only fakes\n"
	i, j := strings.Index(b, "- name: Build macOS app\n"), strings.Index(b, gate)
	if i < 0 || j < i || j > strings.Index(b, "- name: Tar .app bundle") {
		t.Fatalf("build-macos lacks %q between the build and the tar step", gate)
	}
	if s := step(t, b, strings.TrimSuffix(strings.TrimPrefix(gate, "- name: "), "\n")); !strings.Contains(s, "grep -ac '127.0.0.1:8788' \"$BIN\"") {
		t.Errorf("the gate does not grep the binary for the fake feed address:\n%s", s)
	}
}

// Three notarization waits (.app and every DMG), each capped at 60 minutes, plus overhead.
func TestReleaseWorkflow_SignTimeout(t *testing.T) {
	wf := readWorkflow(t)
	m := regexp.MustCompile(`timeout-minutes: (\d+)`).FindStringSubmatch(job(t, wf, "sign-macos"))
	if m == nil {
		t.Fatal("sign-macos has no timeout-minutes")
	}
	got, _ := strconv.Atoi(m[1])
	if want := 60*(1+len(dmgSuffixes(t, wf))) + 20; got < want {
		t.Errorf("sign-macos timeout-minutes is %d, want at least %d", got, want)
	}
}

func TestReleaseWorkflow_ChecksumsAndNotes(t *testing.T) {
	j := job(t, readWorkflow(t), "publish")
	sums := step(t, j, "Generate SHA256 checksums")
	for _, want := range []string{
		"sha256sum *.dmg > checksums.txt",
		"for SUFFIX in $DMG_SUFFIXES; do",
		"portty-${GITHUB_REF_NAME}-${SUFFIX}.dmg",
		"wc -l",
	} {
		if !strings.Contains(sums, want) {
			t.Errorf("checksum step lacks %q:\n%s", want, sums)
		}
	}
	if up := step(t, j, "Upload to GitHub Release"); !strings.Contains(up, "body_path: notes.md") {
		t.Errorf("upload step does not publish notes.md:\n%s", up)
	}
	notes := step(t, j, "Release notes")
	for _, want := range []string{`docs/releases/${GITHUB_REF_NAME}.md`, `cp "$f" notes.md`, "Apple Silicon and macOS 14 or later only."} {
		if !strings.Contains(notes, want) {
			t.Errorf("Release notes step lacks %q:\n%s", want, notes)
		}
	}
	// A final tag without its notes file fails in validate, before any build.
	gate := step(t, job(t, readWorkflow(t), "validate"), "Release notes present (final releases)")
	for _, want := range []string{`*-*) exit 0`, `[ -s "$f" ]`, `exit 1`} {
		if !strings.Contains(gate, want) {
			t.Errorf("release-notes gate lacks %q:\n%s", want, gate)
		}
	}
}

func TestReleaseWorkflow_Arm64Build(t *testing.T) {
	wf := readWorkflow(t)
	b := job(t, wf, "build-macos")
	build := step(t, b, "Build macOS app")
	for _, want := range []string{"wails build -platform darwin/arm64 -tags wailsassets", cgoCFlags, cgoLDFlags} {
		if !strings.Contains(build, want) {
			t.Errorf("Build macOS app lacks %q:\n%s", want, build)
		}
	}
	if strings.Contains(wf, "darwin/universal") {
		t.Error("release.yml still names the universal platform")
	}
	gate := step(t, b, releaseGate)
	if !strings.Contains(gate, "run: bash scripts/verify-bundle.sh build/bin/Portty.app") {
		t.Errorf("the unsigned bundle gate does not run verify-bundle.sh:\n%s", gate)
	}
	if !before(b, "- name: Build macOS app\n", "- name: "+releaseGate) || !before(b, "- name: "+releaseGate, "- name: Tar .app bundle") {
		t.Error("the bundle gate is not between the build and the tar step")
	}
	for _, j := range []string{b, job(t, wf, "sign-macos")} {
		if !strings.Contains(j, "name: portty-darwin-arm64-unsigned\n") {
			t.Error("the unsigned artifact is not portty-darwin-arm64-unsigned on both the upload and the download side")
		}
	}
}

func TestReleaseWorkflow_InsideOutSigning(t *testing.T) {
	wf := readWorkflow(t)
	if !strings.Contains(job(t, wf, "validate"), "run: bash tests/verify-bundle.test.sh") {
		t.Error("the validate job does not run tests/verify-bundle.test.sh")
	}
	if strings.Contains(wf, "--deep") {
		t.Error("release.yml signs or verifies with --deep")
	}
	j := job(t, wf, "sign-macos")
	sign := step(t, j, "Sign .app with hardened runtime")
	// SIGN-03: profile and entitlements are sign-bundle.sh's own defaults, which belong together, and
	// a build macOS would kill for them stops here, not after notarization.
	if want := []string{
		"Sign .app with hardened runtime",
		"run: |",
		`SIGN_IDENTITY="$MACOS_CERTIFICATE_NAME" bash scripts/sign-bundle.sh build/bin/Portty.app`,
		"bash scripts/verify-bundle.sh build/bin/Portty.app --signed",
		"bash scripts/verify-launch.sh build/bin/Portty.app --static",
	}; !slices.Equal(lines(sign), want) {
		t.Errorf("the sign step is\n%s\nwant exactly\n%s", sign, strings.Join(want, "\n"))
	}
	notarize := step(t, j, "Notarize .app")
	if !before(notarize, "xcrun stapler staple build/bin/Portty.app", "bash scripts/verify-bundle.sh build/bin/Portty.app --notarized") {
		t.Errorf("the --notarized gate must follow the staple:\n%s", notarize)
	}
	if !before(j, "- name: Sign .app with hardened runtime\n", "- name: Notarize .app\n") ||
		!before(j, "- name: Notarize .app\n", "- name: Create and sign DMG\n") {
		t.Error("sign-macos steps are not ordered sign, notarize, DMG")
	}
}

func TestBuildWorkflow_Arm64MinOS14(t *testing.T) {
	wf := readRepoFile(t, ".github/workflows/build.yml")
	b := job(t, wf, "build")
	for _, want := range []string{"platform: darwin/arm64", "build (portty, darwin/arm64, macos-latest)", "name: portty-darwin-arm64\n"} {
		if !strings.Contains(wf, want) {
			t.Errorf("build.yml lacks %q", want)
		}
	}
	if strings.Contains(wf, "darwin/universal") {
		t.Error("build.yml still names the universal platform")
	}
	if s := step(t, b, "Build with Wails"); !strings.Contains(s, cgoCFlags) || !strings.Contains(s, cgoLDFlags) {
		t.Errorf("Build with Wails lacks the macOS 14 CGO variables:\n%s", s)
	}
	if s := step(t, b, buildGate); !strings.Contains(s, "run: bash scripts/verify-bundle.sh build/bin/Portty.app") {
		t.Errorf("the bundle gate does not run verify-bundle.sh:\n%s", s)
	}
	if !before(b, "- name: Build with Wails\n", "- name: "+buildGate) || !before(b, "- name: "+buildGate, "- name: Upload macOS artifact\n") {
		t.Error("the bundle gate is not between the build and the upload")
	}
	if s := step(t, b, "Run bundle gate tests (REL-01)"); !strings.Contains(s, "run: bash tests/verify-bundle.test.sh") {
		t.Errorf("the gate tests step does not run tests/verify-bundle.test.sh:\n%s", s)
	}
}

func TestVerifyBundle_PinsTeamAndDR(t *testing.T) {
	v := readRepoFile(t, "scripts/verify-bundle.sh")
	for _, want := range []string{
		`TEAM_ID="` + TeamID + `"`,
		`BUNDLE_ID="app.portty.Portty"`,
		"DESIGNATED_REQUIREMENT='" + v12DesignatedRequirement + "'",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("verify-bundle.sh lacks %q", want)
		}
	}
	sign := readRepoFile(t, "scripts/sign-bundle.sh")
	if !strings.Contains(sign, `BUNDLE_ID="app.portty.Portty"`) {
		t.Error(`sign-bundle.sh lacks BUNDLE_ID="app.portty.Portty"`)
	}
	for _, line := range strings.Split(sign, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && strings.Contains(line, "--deep") {
			t.Errorf("sign-bundle.sh signs with --deep: %s", line)
		}
	}
}

const (
	launchGate      = "App, background service and command launch (SIGN-02)"
	launchGateTests = "Run launch gate tests (SIGN-02)"
)

func TestReleaseWorkflow_LaunchGate(t *testing.T) {
	wf := readWorkflow(t)
	if s := step(t, job(t, wf, "validate"), launchGateTests); !strings.Contains(s, "run: bash tests/verify-launch.test.sh") {
		t.Errorf("validate does not run tests/verify-launch.test.sh:\n%s", s)
	}
	j := job(t, wf, "sign-macos")
	s := step(t, j, launchGate)
	// CANARY_SURVIVOR=report: GitHub's runners have SIP off; only the two workflows set it.
	if want := []string{
		launchGate,
		`run: EXPECTED_VERSION="$GITHUB_REF_NAME" SIGN_IDENTITY="$MACOS_CERTIFICATE_NAME" CANARY_SURVIVOR=report bash scripts/verify-launch.sh build/bin/Portty.app`,
	}; !slices.Equal(lines(s), want) {
		t.Errorf("the launch gate step is\n%s\nwant exactly\n%s", s, strings.Join(want, "\n"))
	}
	// Nor may the jobs around it be told to go on, or the steps get a shell that does.
	if strings.Contains(wf, "continue-on-error") || strings.Contains(wf, "defaults:") {
		t.Error("release.yml sets continue-on-error or defaults")
	}
	for name, needs := range map[string]string{"sign-macos": "needs: [build-macos]", "publish": "needs: [build-macos, sign-macos]"} {
		head, _, _ := strings.Cut(job(t, wf, name), "    steps:\n")
		if !strings.Contains(head, needs+"\n") || strings.Contains(head, "    if:") {
			t.Errorf("%s must run only after its needs passed, without a condition:\n%s", name, head)
		}
	}
	for _, pair := range [][2]string{
		{"Notarize .app", launchGate},
		{launchGate, "Create and sign DMG"},
		{"Create and sign DMG", "Upload signed DMG"},
	} {
		if !before(j, "- name: "+pair[0]+"\n", "- name: "+pair[1]+"\n") {
			t.Errorf("sign-macos: %q does not come before %q", pair[0], pair[1])
		}
	}
	if strings.Contains(wf, "spike/") {
		t.Error("release.yml names the spike folder")
	}
}

func TestBuildWorkflow_LaunchGate(t *testing.T) {
	b := job(t, readRepoFile(t, ".github/workflows/build.yml"), "build")
	if s := step(t, b, launchGateTests); !strings.Contains(s, "run: bash tests/verify-launch.test.sh") {
		t.Errorf("the launch gate tests step does not run tests/verify-launch.test.sh:\n%s", s)
	}
	s := step(t, b, launchGate)
	if !strings.Contains(s, "run: EXPECTED_VERSION=dev SIGN_IDENTITY=- CANARY_SURVIVOR=report bash scripts/verify-launch.sh build/bin/Portty.app") ||
		strings.Contains(s, "continue-on-error") {
		t.Errorf("the launch gate step does not run the gate ad-hoc:\n%s", s)
	}
	if !before(b, "- name: "+buildGate+"\n", "- name: "+launchGate+"\n") || !before(b, "- name: "+launchGate+"\n", "- name: Upload macOS artifact\n") {
		t.Error("the launch gate is not between the bundle gate and the upload")
	}
}

func TestVerifyLaunch_PinsTeam(t *testing.T) {
	if s := readRepoFile(t, "scripts/verify-launch.sh"); !strings.Contains(s, `TEAM_ID="`+TeamID+`"`) {
		t.Errorf("verify-launch.sh does not pin TEAM_ID %s", TeamID)
	}
}

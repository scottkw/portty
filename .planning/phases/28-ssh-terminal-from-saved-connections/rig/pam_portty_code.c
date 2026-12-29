// Test-only PAM module for the Phase 28 VM check (M-249): asks for a one-time code.
// Install it only in the test VM, under its own service name (/etc/pam.d/portty-code).
// Build: xcrun clang -arch arm64e -arch x86_64 -bundle -DPORTTY_CODE='"<digits>"' pam_portty_code.c -lpam
// The accepted code is given at build time, so none is committed.
//
// Phase 29 (M-262), two more services built with -DPORTTY_PASSWORD='"<text>"' too:
//   auth argument "password": asks "Password:" first, then for the code (/etc/pam.d/portty-both).
//   auth and account argument "change": asks "Password:", then wants a new one (/etc/pam.d/portty-change).
#include <security/pam_appl.h>
#include <security/pam_modules.h>
#include <stdlib.h>
#include <string.h>

#ifndef PORTTY_CODE
#error "build with -DPORTTY_CODE=\"<digits>\""
#endif
#ifndef PORTTY_PASSWORD
#define PORTTY_PASSWORD PORTTY_CODE
#endif

// ask puts one hidden question; want NULL takes any answer that isn't empty.
static int ask(pam_handle_t *pamh, const char *question, const char *want) {
	const void *item = NULL;
	if (pam_get_item(pamh, PAM_CONV, &item) != PAM_SUCCESS || item == NULL) {
		return PAM_AUTH_ERR;
	}
	const struct pam_conv *conv = item;
	struct pam_message msg = {PAM_PROMPT_ECHO_OFF, (char *)question};
	const struct pam_message *msgs = &msg;
	struct pam_response *resp = NULL;
	if (conv->conv(1, &msgs, &resp, conv->appdata_ptr) != PAM_SUCCESS || resp == NULL) {
		return PAM_AUTH_ERR;
	}
	int ok = 0;
	if (resp->resp != NULL) {
		ok = want == NULL ? resp->resp[0] != 0 : strcmp(resp->resp, want) == 0;
		memset(resp->resp, 0, strlen(resp->resp));
		free(resp->resp);
	}
	free(resp);
	return ok ? PAM_SUCCESS : PAM_AUTH_ERR;
}

static int has(int argc, const char **argv, const char *word) {
	for (int i = 0; i < argc; i++) {
		if (strcmp(argv[i], word) == 0) {
			return 1;
		}
	}
	return 0;
}

PAM_EXTERN int pam_sm_authenticate(pam_handle_t *pamh, int flags, int argc, const char **argv) {
	int change = has(argc, argv, "change");
	if (change || has(argc, argv, "password")) {
		int rc = ask(pamh, "Password:", PORTTY_PASSWORD);
		if (rc != PAM_SUCCESS || change) {
			return rc;
		}
	}
	return ask(pamh, "Verification code: ", PORTTY_CODE);
}

// The password is always too old for "change"; the new one is asked for and thrown away.
PAM_EXTERN int pam_sm_acct_mgmt(pam_handle_t *pamh, int flags, int argc, const char **argv) {
	return has(argc, argv, "change") ? PAM_NEW_AUTHTOK_REQD : PAM_SUCCESS;
}

PAM_EXTERN int pam_sm_chauthtok(pam_handle_t *pamh, int flags, int argc, const char **argv) {
	if (flags & PAM_PRELIM_CHECK) {
		return PAM_SUCCESS;
	}
	int rc = ask(pamh, "New password:", NULL);
	return rc == PAM_SUCCESS ? ask(pamh, "Retype new password:", NULL) : rc;
}

PAM_EXTERN int pam_sm_setcred(pam_handle_t *pamh, int flags, int argc, const char **argv) {
	return PAM_SUCCESS;
}

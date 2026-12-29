// Test-only PAM module for the Phase 28 VM check (M-249): asks for a one-time code.
// Install it only in the test VM, under its own service name (/etc/pam.d/portty-code).
// Build: xcrun clang -arch arm64e -arch x86_64 -bundle -DPORTTY_CODE='"<digits>"' pam_portty_code.c -lpam
// The accepted code is given at build time, so none is committed.
#include <security/pam_appl.h>
#include <security/pam_modules.h>
#include <stdlib.h>
#include <string.h>

#ifndef PORTTY_CODE
#error "build with -DPORTTY_CODE=\"<digits>\""
#endif

PAM_EXTERN int pam_sm_authenticate(pam_handle_t *pamh, int flags, int argc, const char **argv) {
	const void *item = NULL;
	if (pam_get_item(pamh, PAM_CONV, &item) != PAM_SUCCESS || item == NULL) {
		return PAM_AUTH_ERR;
	}
	const struct pam_conv *conv = item;
	struct pam_message msg = {PAM_PROMPT_ECHO_OFF, "Verification code: "};
	const struct pam_message *msgs = &msg;
	struct pam_response *resp = NULL;
	if (conv->conv(1, &msgs, &resp, conv->appdata_ptr) != PAM_SUCCESS || resp == NULL) {
		return PAM_AUTH_ERR;
	}
	int ok = 0;
	if (resp->resp != NULL) {
		ok = strcmp(resp->resp, PORTTY_CODE) == 0;
		memset(resp->resp, 0, strlen(resp->resp));
		free(resp->resp);
	}
	free(resp);
	return ok ? PAM_SUCCESS : PAM_AUTH_ERR;
}

PAM_EXTERN int pam_sm_setcred(pam_handle_t *pamh, int flags, int argc, const char **argv) {
	return PAM_SUCCESS;
}

package keychain

// The file-based login Keychain: no access group, so an item's access list
// names the app that made it, by its signature. The group in Portty's
// entitlements belongs to the other keychain, so every query says which one it
// means. Interaction is switched off for the process and each query also
// refuses a window, because neither is proven to be enough alone.

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#cgo CFLAGS: -Wno-deprecated-declarations
#include <CoreFoundation/CoreFoundation.h>
#include <Security/Security.h>
#include <stdlib.h>
#include <string.h>

static void pk_quiet(void) { SecKeychainSetUserInteractionAllowed(false); }

static CFMutableDictionaryRef pk_query(const char *service, const char *account) {
	CFMutableDictionaryRef q = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFStringRef s = CFStringCreateWithCString(NULL, service, kCFStringEncodingUTF8);
	CFStringRef a = CFStringCreateWithCString(NULL, account, kCFStringEncodingUTF8);
	CFDictionarySetValue(q, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(q, kSecAttrService, s);
	CFDictionarySetValue(q, kSecAttrAccount, a);
	CFDictionarySetValue(q, kSecUseAuthenticationUI, kSecUseAuthenticationUIFail);
	CFDictionarySetValue(q, kSecUseDataProtectionKeychain, kCFBooleanFalse);
	CFRelease(s);
	CFRelease(a);
	return q;
}

static OSStatus pk_read(const char *service, const char *account, void **out, int *n) {
	CFMutableDictionaryRef q = pk_query(service, account);
	CFDictionarySetValue(q, kSecReturnData, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef found = NULL;
	OSStatus status = SecItemCopyMatching(q, &found);
	CFRelease(q);
	if (status == errSecSuccess) {
		*n = (int)CFDataGetLength((CFDataRef)found);
		*out = malloc(*n + 1);
		memcpy(*out, CFDataGetBytePtr((CFDataRef)found), *n);
		CFRelease(found);
	}
	return status;
}

// Attributes only: the secret is not touched, so its access list is not asked.
// *out stays NULL for an item without a comment.
static OSStatus pk_note(const char *service, const char *account, void **out, int *n) {
	CFMutableDictionaryRef q = pk_query(service, account);
	CFDictionarySetValue(q, kSecReturnAttributes, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef found = NULL;
	OSStatus status = SecItemCopyMatching(q, &found);
	CFRelease(q);
	if (status != errSecSuccess) {
		return status;
	}
	CFStringRef note = CFDictionaryGetValue((CFDictionaryRef)found, kSecAttrComment);
	CFDataRef d = note ? CFStringCreateExternalRepresentation(NULL, note, kCFStringEncodingUTF8, '?') : NULL;
	if (d) {
		*n = (int)CFDataGetLength(d);
		*out = malloc(*n + 1);
		memcpy(*out, CFDataGetBytePtr(d), *n);
		CFRelease(d);
	}
	CFRelease(found);
	return status;
}

static OSStatus pk_write(const char *service, const char *account, const char *note, const void *data, int n) {
	CFMutableDictionaryRef q = pk_query(service, account);
	CFDataRef d = CFDataCreate(NULL, data, n);
	CFStringRef c = CFStringCreateWithCString(NULL, note, kCFStringEncodingUTF8);
	CFDictionarySetValue(q, kSecValueData, d);
	if (c) {
		CFDictionarySetValue(q, kSecAttrComment, c);
	}
	OSStatus status = SecItemAdd(q, NULL);
	if (status == errSecDuplicateItem) {
		CFDictionaryRemoveValue(q, kSecValueData);
		CFDictionaryRemoveValue(q, kSecAttrComment); // part of the change, not of the search
		CFMutableDictionaryRef change = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
		CFDictionarySetValue(change, kSecValueData, d);
		if (c) {
			CFDictionarySetValue(change, kSecAttrComment, c);
		}
		status = SecItemUpdate(q, change);
		CFRelease(change);
	}
	if (c) {
		CFRelease(c);
	}
	CFRelease(d);
	CFRelease(q);
	return status;
}

static OSStatus pk_delete(const char *service, const char *account) {
	CFMutableDictionaryRef q = pk_query(service, account);
	OSStatus status = SecItemDelete(q);
	CFRelease(q);
	return status;
}

static int pk_locked(void) {
	SecKeychainStatus state = 0;
	return SecKeychainGetStatus(NULL, &state) == errSecSuccess && !(state & kSecUnlockStateStatus);
}
*/
import "C"

import (
	"fmt"
	"sync"
	"unsafe"
)

var quiet = sync.OnceFunc(func() { C.pk_quiet() })

func read(account string) ([]byte, error) {
	quiet()
	service, name := C.CString(service), C.CString(account)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(name))
	var out unsafe.Pointer
	var n C.int
	if status := C.pk_read(service, name, &out, &n); status != C.errSecSuccess {
		return nil, failure(status)
	}
	data := C.GoBytes(out, n)
	C.memset(out, 0, C.size_t(n))
	C.free(out)
	return data, nil
}

func note(account string) ([]byte, error) {
	quiet()
	service, name := C.CString(service), C.CString(account)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(name))
	var out unsafe.Pointer
	var n C.int
	if status := C.pk_note(service, name, &out, &n); status != C.errSecSuccess {
		return nil, failure(status)
	}
	if out == nil {
		return nil, nil
	}
	defer C.free(out)
	return C.GoBytes(out, n), nil
}

func write(account, note string, data []byte) error {
	quiet()
	service, name, comment, secret := C.CString(service), C.CString(account), C.CString(note), C.CBytes(data)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(comment))
	defer C.free(secret)
	defer C.memset(secret, 0, C.size_t(len(data))) // runs before the free
	if status := C.pk_write(service, name, comment, secret, C.int(len(data))); status != C.errSecSuccess {
		return failure(status)
	}
	return nil
}

func remove(account string) error {
	quiet()
	service, name := C.CString(service), C.CString(account)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(name))
	switch status := C.pk_delete(service, name); status {
	case C.errSecSuccess, C.errSecItemNotFound:
		return nil
	default:
		return failure(status)
	}
}

// failure sorts a status: the Keychain's own state tells locked from the rest.
func failure(status C.OSStatus) error {
	if status == C.errSecItemNotFound {
		return ErrNotFound
	}
	kind := ErrUnusable
	if C.pk_locked() != 0 {
		kind = ErrLocked
	}
	return fmt.Errorf("%w (status %d)", kind, int(status))
}

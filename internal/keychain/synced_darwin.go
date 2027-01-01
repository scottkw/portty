//go:build !vmpreview

package keychain

// iCloud Keychain. Every query comes from ps_query, which names the group, the synced items and the
// keychain they are in; none is shared with keychain_darwin.go, so no call can touch the other side.
// An item is made here as a synced one. Portty never turns an existing item into one: that moves it.

/*
#include <CoreFoundation/CoreFoundation.h>
#include <Security/Security.h>
#include <stdlib.h>
#include <string.h>

static CFMutableDictionaryRef ps_query(const char *service, const char *group, const char *account) {
	CFMutableDictionaryRef q = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFStringRef s = CFStringCreateWithCString(NULL, service, kCFStringEncodingUTF8);
	CFStringRef g = CFStringCreateWithCString(NULL, group, kCFStringEncodingUTF8);
	CFStringRef a = CFStringCreateWithCString(NULL, account, kCFStringEncodingUTF8);
	CFDictionarySetValue(q, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(q, kSecAttrService, s);
	CFDictionarySetValue(q, kSecAttrAccount, a);
	CFDictionarySetValue(q, kSecAttrAccessGroup, g);
	CFDictionarySetValue(q, kSecAttrSynchronizable, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecUseDataProtectionKeychain, kCFBooleanTrue);
	CFRelease(s);
	CFRelease(g);
	CFRelease(a);
	return q;
}

static void ps_copy(CFDataRef d, void **out, int *n) {
	*n = (int)CFDataGetLength(d);
	*out = malloc(*n + 1);
	memcpy(*out, CFDataGetBytePtr(d), *n);
}

static OSStatus ps_read(const char *service, const char *group, const char *account, void **out, int *n) {
	CFMutableDictionaryRef q = ps_query(service, group, account);
	CFDictionarySetValue(q, kSecReturnData, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef found = NULL;
	OSStatus status = SecItemCopyMatching(q, &found);
	CFRelease(q);
	if (status == errSecSuccess) {
		ps_copy((CFDataRef)found, out, n);
		CFRelease(found);
	}
	return status;
}

// Attributes only. *out stays NULL for an item without a comment.
static OSStatus ps_note(const char *service, const char *group, const char *account, void **out, int *n) {
	CFMutableDictionaryRef q = ps_query(service, group, account);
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
		ps_copy(d, out, n);
		CFRelease(d);
	}
	CFRelease(found);
	return status;
}

static OSStatus ps_write(const char *service, const char *group, const char *account, const char *note, const void *data, int n) {
	CFMutableDictionaryRef q = ps_query(service, group, account);
	CFMutableDictionaryRef change = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFDataRef d = CFDataCreate(NULL, data, n);
	CFStringRef c = CFStringCreateWithCString(NULL, note, kCFStringEncodingUTF8);
	CFDictionarySetValue(change, kSecValueData, d);
	if (c) {
		CFDictionarySetValue(change, kSecAttrComment, c);
		CFRelease(c);
	}
	CFRelease(d);
	OSStatus status = SecItemUpdate(q, change);
	if (status == errSecItemNotFound) {
		CFDictionarySetValue(q, kSecValueData, CFDictionaryGetValue(change, kSecValueData));
		if (CFDictionaryContainsKey(change, kSecAttrComment)) {
			CFDictionarySetValue(q, kSecAttrComment, CFDictionaryGetValue(change, kSecAttrComment));
		}
		CFDictionarySetValue(q, kSecAttrAccessible, kSecAttrAccessibleAfterFirstUnlock);
		status = SecItemAdd(q, NULL);
	}
	CFRelease(change);
	CFRelease(q);
	return status;
}

static OSStatus ps_delete(const char *service, const char *group, const char *account) {
	CFMutableDictionaryRef q = ps_query(service, group, account);
	OSStatus status = SecItemDelete(q);
	CFRelease(q);
	return status;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// syncedNames are the three texts of every query; free gives them back.
func syncedNames(account string) (service, group, name *C.char, free func()) {
	service, group, name = C.CString(syncedService), C.CString(syncedGroup), C.CString(account)
	return service, group, name, func() {
		C.free(unsafe.Pointer(service))
		C.free(unsafe.Pointer(group))
		C.free(unsafe.Pointer(name))
	}
}

func readSynced(account string) ([]byte, error) {
	service, group, name, free := syncedNames(account)
	defer free()
	var out unsafe.Pointer
	var n C.int
	if status := C.ps_read(service, group, name, &out, &n); status != C.errSecSuccess {
		return nil, syncedFailure(status)
	}
	data := C.GoBytes(out, n)
	C.memset(out, 0, C.size_t(n))
	C.free(out)
	return data, nil
}

func noteSynced(account string) ([]byte, error) {
	service, group, name, free := syncedNames(account)
	defer free()
	var out unsafe.Pointer
	var n C.int
	if status := C.ps_note(service, group, name, &out, &n); status != C.errSecSuccess {
		return nil, syncedFailure(status)
	}
	if out == nil {
		return nil, nil
	}
	defer C.free(out)
	return C.GoBytes(out, n), nil
}

func writeSynced(account, note string, data []byte) error {
	service, group, name, free := syncedNames(account)
	defer free()
	comment, secret := C.CString(note), C.CBytes(data)
	defer C.free(unsafe.Pointer(comment))
	defer C.free(secret)
	defer C.memset(secret, 0, C.size_t(len(data))) // runs before the free
	if status := C.ps_write(service, group, name, comment, secret, C.int(len(data))); status != C.errSecSuccess {
		return syncedFailure(status)
	}
	return nil
}

func removeSynced(account string) error {
	service, group, name, free := syncedNames(account)
	defer free()
	switch status := C.ps_delete(service, group, name); status {
	case C.errSecSuccess, C.errSecItemNotFound:
		return nil
	default:
		return syncedFailure(status)
	}
}

// syncedFailure sorts a status. A build without the entitlement is never called locked.
func syncedFailure(status C.OSStatus) error {
	kind := ErrUnusable
	switch status {
	case C.errSecItemNotFound:
		return ErrNotFound
	case C.errSecMissingEntitlement:
		kind = ErrNoAccess
	case C.errSecInteractionNotAllowed: // before the first unlock
		kind = ErrLocked
	}
	return fmt.Errorf("%w (status %d)", kind, int(status))
}

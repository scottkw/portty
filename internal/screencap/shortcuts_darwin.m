// shortcuts_darwin.m: the user's symbolic hot keys (com.apple.symbolichotkeys,
// the dictionary System Settings > Keyboard Shortcuts writes) as JSON in a
// malloc'd buffer the caller frees. The parse is pure Go (shortcuts.go).
// Compiled by cgo with ARC on (media_darwin.go sets the flags). Every function
// returns 0 or an error code and is wrapped in @try/@catch, because an uncaught
// ObjC exception would end the daemon on an unattended Mac.

#import <Foundation/Foundation.h>
#include <math.h>
#include <stdlib.h>
#include <string.h>

enum { kPCHotkeyExceptionErr = -90501, kPCHotkeyTypeErr = -90502, kPCHotkeyJSONErr = -90503, kPCHotkeyNilErr = -90504 };

// pcHotkeySafe keeps only what JSON can hold: string-keyed dictionaries,
// arrays, strings, booleans and finite numbers. Anything else (NSData, NSDate,
// NaN, a non-string key, nesting past 8) is dropped, because NSJSONSerialization
// throws on it instead of returning an error.
static id pcHotkeySafe(id v, int depth) {
	if (depth > 8) {
		return nil;
	}
	if ([v isKindOfClass:[NSString class]]) {
		return v;
	}
	if ([v isKindOfClass:[NSNumber class]]) {
		return isfinite([(NSNumber *)v doubleValue]) ? v : nil;
	}
	if ([v isKindOfClass:[NSDictionary class]]) {
		NSMutableDictionary *out = [NSMutableDictionary dictionary];
		for (id k in (NSDictionary *)v) {
			if (![k isKindOfClass:[NSString class]]) {
				continue;
			}
			id s = pcHotkeySafe([(NSDictionary *)v objectForKey:k], depth + 1);
			if (s != nil) {
				out[k] = s;
			}
		}
		return out;
	}
	if ([v isKindOfClass:[NSArray class]]) {
		NSMutableArray *out = [NSMutableArray array];
		for (id e in (NSArray *)v) {
			id s = pcHotkeySafe(e, depth + 1);
			if (s != nil) {
				[out addObject:s];
			}
		}
		return out;
	}
	return nil;
}

// pcHotkeyJSON serializes v. nil (no such preference: a Mac never customized)
// is an empty dictionary, so every id keeps its macOS default; a value that is
// not a dictionary is an error.
static int pcHotkeyJSON(id v, char **json, int *n) {
	if (v == nil) {
		v = @{};
	}
	if (![v isKindOfClass:[NSDictionary class]]) {
		return kPCHotkeyTypeErr;
	}
	id safe = pcHotkeySafe(v, 0);
	if (safe == nil || ![NSJSONSerialization isValidJSONObject:safe]) {
		return kPCHotkeyJSONErr;
	}
	NSError *err = nil;
	NSData *data = [NSJSONSerialization dataWithJSONObject:safe options:0 error:&err];
	if (data == nil) {
		return kPCHotkeyJSONErr;
	}
	char *buf = malloc(data.length > 0 ? data.length : 1);
	if (buf == NULL) {
		return kPCHotkeyNilErr;
	}
	memcpy(buf, data.bytes, data.length);
	*json = buf;
	*n = (int)data.length;
	return 0;
}

// Reads AppleSymbolicHotKeys freshly: synchronize drops this process's cache
// first, so a change in System Settings is seen at the next hello.
int pc_symbolic_hotkeys(char **json, int *n) {
	@autoreleasepool {
		@try {
			CFStringRef app = CFSTR("com.apple.symbolichotkeys");
			CFPreferencesAppSynchronize(app); // its result is not an error signal
			id v = CFBridgingRelease(CFPreferencesCopyAppValue(CFSTR("AppleSymbolicHotKeys"), app));
			return pcHotkeyJSON(v, json, n);
		} @catch (NSException *e) {
			return kPCHotkeyExceptionErr;
		} @catch (id e) { // any other thrown object, which the clause above does not match
			return kPCHotkeyExceptionErr;
		}
	}
}

// Builds a synthetic dictionary in memory and runs it through pcHotkeyJSON, for
// tests only; it reads no preferences. Kind 0: the spec's remapped Mac.
// Kind 1: kind 0 plus values JSON cannot hold. Kind 2: absent. Kind 3: not a
// dictionary.
int pc_symbolic_hotkeys_sample(int kind, char **json, int *n) {
	@autoreleasepool {
		@try {
			NSMutableDictionary *d = [@{
				@"79": @{@"enabled": @YES, @"value": @{@"parameters": @[@65535, @123, @9699328], @"type": @"standard"}},
				@"81": @{@"enabled": @YES, @"value": @{@"parameters": @[@65535, @124, @9699328], @"type": @"standard"}},
				@"64": @{@"enabled": @NO, @"value": @{@"parameters": @[@32, @49, @1048576], @"type": @"standard"}},
				@"15": @{@"enabled": @NO},
			} mutableCopy];
			switch (kind) {
			case 0:
				return pcHotkeyJSON(d, json, n);
			case 1:
				d[@"36"] = @{@"enabled": @YES, @"value": [NSData dataWithBytes:"x" length:1]};
				d[@"33"] = @{@"enabled": [NSDate date], @"value": @{@"parameters": @[@65535, @125, @8650752], @"type": @"standard"}};
				d[@"32"] = @{@"enabled": @YES, @"value": @{@"parameters": @[@65535, @(NAN), @262144], @"type": @"standard"}};
				d[@99] = @{@"enabled": @YES};
				return pcHotkeyJSON(d, json, n);
			case 2:
				return pcHotkeyJSON(nil, json, n);
			default:
				return pcHotkeyJSON(@[d], json, n);
			}
		} @catch (NSException *e) {
			return kPCHotkeyExceptionErr;
		} @catch (id e) { // any other thrown object, which the clause above does not match
			return kPCHotkeyExceptionErr;
		}
	}
}

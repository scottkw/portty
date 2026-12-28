// probe_darwin.m: the Apple calls of Portty Probe (prototypes in bridge_darwin.go). The
// const char * results are malloc'd JSON that Go copies and frees. Compiled with ARC.

#import <AppKit/AppKit.h>
#import <Foundation/Foundation.h>
#import <Security/Security.h>
#import <Security/SecTask.h>

// The probe's own Keychain service and access group. Every SecItem query is pinned to both, so
// no other item can be read, changed or deleted.
static NSString *const kService = @"app.portty.iCloudProbe";
static NSString *const kGroup = @"S2K7P43927.app.portty.iCloudProbe";

static const char *jsonC(NSDictionary *d) {
	NSData *data = [NSJSONSerialization dataWithJSONObject:d options:NSJSONWritingSortedKeys error:NULL];
	return strndup(data.bytes, data.length);
}

// The key-value store and its notification state are used on the main thread only.
static void onMain(dispatch_block_t block) {
	if (NSThread.isMainThread) {
		block();
	} else {
		dispatch_sync(dispatch_get_main_queue(), block);
	}
}

static id entitlement(CFStringRef key) {
	SecTaskRef task = SecTaskCreateFromSelf(NULL);
	if (task == NULL) return nil;
	id value = CFBridgingRelease(SecTaskCopyValueForEntitlement(task, key, NULL));
	CFRelease(task);
	return value;
}

const char *pb_info(void) {
	id kv = entitlement(CFSTR("com.apple.developer.ubiquity-kvstore-identifier"));
	id groups = entitlement(CFSTR("keychain-access-groups"));
	return jsonC(@{
		@"bundlePath" : NSBundle.mainBundle.bundlePath ?: @"",
		@"bundleID" : NSBundle.mainBundle.bundleIdentifier ?: @"",
		@"kvstore" : [kv isKindOfClass:NSString.class] ? kv : @"",
		@"groups" : [groups isKindOfClass:NSArray.class] ? groups : @[],
		@"icloudToken" : NSFileManager.defaultManager.ubiquityIdentityToken != nil ? @YES : @NO,
	});
}

static NSNumber *gReason;
static NSMutableSet<NSString *> *gKeys;

// The observer is registered before the first synchronize, which every caller reaches through here.
static NSUbiquitousKeyValueStore *kvStore(void) {
	static NSUbiquitousKeyValueStore *store;
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		store = NSUbiquitousKeyValueStore.defaultStore;
		gKeys = [NSMutableSet set];
		[NSNotificationCenter.defaultCenter
			addObserverForName:NSUbiquitousKeyValueStoreDidChangeExternallyNotification
			            object:store
			             queue:NSOperationQueue.mainQueue
			        usingBlock:^(NSNotification *n) {
				        gReason = n.userInfo[NSUbiquitousKeyValueStoreChangeReasonKey];
				        [gKeys addObjectsFromArray:n.userInfo[NSUbiquitousKeyValueStoreChangedKeysKey] ?: @[]];
			        }];
	});
	return store;
}

int pb_kv_sync(void) {
	__block BOOL ok = NO;
	onMain(^{ ok = [kvStore() synchronize]; });
	return ok ? 1 : 0;
}

// The value plus the external change seen since the previous get.
const char *pb_kv_get(const char *key) {
	NSString *k = @(key);
	__block const char *out = NULL;
	onMain(^{
		NSString *value = [kvStore() stringForKey:k];
		out = jsonC(@{
			@"value" : value ?: @"",
			@"changeReason" : gReason ?: (id)NSNull.null,
			@"changedKeys" : gKeys.allObjects,
		});
		gReason = nil;
		[gKeys removeAllObjects];
	});
	return out;
}

// A NULL value removes the key.
void pb_kv_set(const char *key, const char *value) {
	NSString *k = @(key), *v = value != NULL ? @(value) : nil;
	onMain(^{
		if (v != nil) {
			[kvStore() setString:v forKey:k];
		} else {
			[kvStore() removeObjectForKey:k];
		}
	});
}

static NSMutableDictionary *kcQuery(const char *account) {
	return [@{
		(id)kSecClass : (id)kSecClassGenericPassword,
		(id)kSecAttrService : kService,
		(id)kSecAttrAccount : @(account),
		(id)kSecAttrAccessGroup : kGroup,
		(id)kSecAttrSynchronizable : @YES,
		(id)kSecUseDataProtectionKeychain : @YES,
	} mutableCopy];
}

static const char *kcResult(OSStatus status, NSString *value) {
	NSString *text = CFBridgingRelease(SecCopyErrorMessageString(status, NULL));
	return jsonC(@{@"osstatus" : @(status), @"osstatusText" : text ?: @"", @"value" : value ?: @""});
}

const char *pb_kc_get(const char *account) {
	NSMutableDictionary *q = kcQuery(account);
	q[(id)kSecReturnData] = @YES;
	q[(id)kSecMatchLimit] = (id)kSecMatchLimitOne;
	CFTypeRef found = NULL;
	OSStatus status = SecItemCopyMatching((__bridge CFDictionaryRef)q, &found);
	NSData *data = CFBridgingRelease(found);
	return kcResult(status, data != nil ? [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding] : nil);
}

const char *pb_kc_set(const char *account, const char *value) {
	NSData *data = [@(value) dataUsingEncoding:NSUTF8StringEncoding];
	NSMutableDictionary *add = kcQuery(account);
	add[(id)kSecValueData] = data;
	add[(id)kSecAttrAccessible] = (id)kSecAttrAccessibleAfterFirstUnlock;
	OSStatus status = SecItemAdd((__bridge CFDictionaryRef)add, NULL);
	if (status == errSecDuplicateItem) {
		status = SecItemUpdate((__bridge CFDictionaryRef)kcQuery(account),
		                       (__bridge CFDictionaryRef) @{(id)kSecValueData : data});
	}
	return kcResult(status, nil);
}

const char *pb_kc_delete(const char *account) {
	return kcResult(SecItemDelete((__bridge CFDictionaryRef)kcQuery(account)), nil);
}

// The daemon's main thread. The port keeps the run loop from returning at once.
void pb_run_loop(void) {
	[NSRunLoop.mainRunLoop addPort:[NSMachPort port] forMode:NSDefaultRunLoopMode];
	[NSRunLoop.mainRunLoop run];
}

static NSTextField *gText;

@interface PBDelegate : NSObject <NSApplicationDelegate>
@end
@implementation PBDelegate
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)app {
	return YES;
}
@end

void pb_run_app(void) {
	static PBDelegate *delegate;
	static id activity;
	[NSApplication sharedApplication];
	delegate = [PBDelegate new];
	NSApp.delegate = delegate;
	[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
	NSWindow *w = [[NSWindow alloc]
		initWithContentRect:NSMakeRect(0, 0, 640, 280)
		          styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable |
		                    NSWindowStyleMaskResizable
		            backing:NSBackingStoreBuffered
		              defer:NO];
	w.title = @"Portty Probe";
	w.releasedWhenClosed = NO;
	gText = [NSTextField wrappingLabelWithString:@""];
	gText.font = [NSFont monospacedSystemFontOfSize:12 weight:NSFontWeightRegular];
	gText.frame = NSInsetRect(w.contentView.bounds, 16, 16);
	gText.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	[w.contentView addSubview:gText];
	[w center];
	[w makeKeyAndOrderFront:nil];
	// Without this, App Nap stretches the 30 s tick of a covered window.
	activity = [NSProcessInfo.processInfo beginActivityWithOptions:NSActivityUserInitiatedAllowingIdleSystemSleep
	                                                        reason:@"iCloud sync test"];
	[NSApp run];
}

void pb_window_text(const char *text) {
	NSString *s = @(text);
	dispatch_async(dispatch_get_main_queue(), ^{ gText.stringValue = s; });
}

// icloud_darwin.m: iCloud's key-value storage and the Mac's iCloud identity (Phase 32). It passes
// things on and decides nothing. Everything happens on the main thread, as in the probe that was
// measured (spike/icloud). The storage only works in a build that has the entitlement; in any other
// one macOS answers with nothing and nothing here fails.
//
// Not compiled with ARC, like the other .m files of the app.

#import <Foundation/Foundation.h>
#include <stdlib.h>
#include <string.h>

extern void porttyICloudChanged(int reason);

static void onMain(dispatch_block_t block) {
	if ([NSThread isMainThread]) {
		block();
	} else {
		dispatch_sync(dispatch_get_main_queue(), block);
	}
}

// copied returns the bytes for Go, which frees them; never NULL for data that isn't nil.
static void *copied(NSData *data, size_t *len) {
	*len = 0;
	if (data == nil) {
		return NULL;
	}
	void *p = malloc([data length] + 1);
	if (p != NULL) {
		memcpy(p, [data bytes], [data length]);
		*len = [data length];
	}
	return p;
}

// store is the storage. The observer has to be there before the first synchronize, which downloads.
static NSUbiquitousKeyValueStore *store(void) {
	static dispatch_once_t once;
	NSUbiquitousKeyValueStore *kv = [NSUbiquitousKeyValueStore defaultStore];
	dispatch_once(&once, ^{
		[[NSNotificationCenter defaultCenter]
			addObserverForName:NSUbiquitousKeyValueStoreDidChangeExternallyNotification
			            object:kv
			             queue:[NSOperationQueue mainQueue]
			        usingBlock:^(NSNotification *n) {
				        id reason = [[n userInfo] objectForKey:NSUbiquitousKeyValueStoreChangeReasonKey];
				        porttyICloudChanged([reason isKindOfClass:[NSNumber class]] ? [reason intValue] : 0);
			        }];
		// Someone signed in or out, or turned iCloud Drive on or off.
		[[NSNotificationCenter defaultCenter]
			addObserverForName:NSUbiquityIdentityDidChangeNotification
			            object:nil
			             queue:[NSOperationQueue mainQueue]
			        usingBlock:^(NSNotification *n) {
				        porttyICloudChanged(-1); // cloudsync.NoticeIdentity
			        }];
	});
	return kv;
}

void porttyICloudStart(void) {
	onMain(^{
		@autoreleasepool {
			[store() synchronize];
		}
	});
}

// porttyICloudAccount returns the identity token in a form that can be kept.
void *porttyICloudAccount(size_t *len) {
	__block void *out = NULL;
	onMain(^{
		@autoreleasepool {
			id token = [[NSFileManager defaultManager] ubiquityIdentityToken];
			NSData *data = nil;
			if (token != nil) {
				data = [NSKeyedArchiver archivedDataWithRootObject:token requiringSecureCoding:NO error:NULL];
			}
			out = copied(data, len);
		}
	});
	return out;
}

int porttyICloudSameAccount(const void *saved, size_t len) {
	__block int same = 0;
	onMain(^{
		@autoreleasepool {
			id token = [[NSFileManager defaultManager] ubiquityIdentityToken];
			if (token == nil) {
				return;
			}
			// Apple documents no class for the token, so it can't be named here. The bytes are from
			// Portty's own file; if they can't be read, the account counts as another one.
			@try {
				NSKeyedUnarchiver *u = [[[NSKeyedUnarchiver alloc] initForReadingFromData:[NSData dataWithBytes:saved length:len] error:NULL] autorelease];
				[u setRequiresSecureCoding:NO];
				same = [token isEqual:[u decodeObjectForKey:NSKeyedArchiveRootObjectKey]] ? 1 : 0;
			} @catch (NSException *e) {
				same = 0;
			}
		}
	});
	return same;
}

// porttyICloudRead returns {key: base64 of the text, or null for a value that isn't a text}. With
// namesOnly every value is null.
void *porttyICloudRead(int namesOnly, size_t *len) {
	__block void *out = NULL;
	onMain(^{
		@autoreleasepool {
			NSUbiquitousKeyValueStore *kv = store();
			[kv synchronize]; // what is on disk; it doesn't wait for the network
			NSDictionary *all = [kv dictionaryRepresentation];
			NSMutableDictionary *texts = [NSMutableDictionary dictionary];
			for (id key in all) {
				if (![key isKindOfClass:[NSString class]] || ![key canBeConvertedToEncoding:NSUTF8StringEncoding]) {
					continue; // no key of Portty's
				}
				id value = [all objectForKey:key];
				NSData *text = !namesOnly && [value isKindOfClass:[NSString class]] ? [value dataUsingEncoding:NSUTF8StringEncoding] : nil;
				[texts setObject:(text != nil ? (id)[text base64EncodedStringWithOptions:0] : (id)[NSNull null]) forKey:key];
			}
			out = copied([NSJSONSerialization dataWithJSONObject:texts options:0 error:NULL], len);
		}
	});
	return out;
}

// porttyICloudWrite takes {"set": {key: text}, "remove": [key]}. It returns 0 if nothing of it was
// understood or the storage refused it.
int porttyICloudWrite(const void *json, size_t len) {
	__block int ok = 0;
	onMain(^{
		@autoreleasepool {
			NSData *data = [NSData dataWithBytes:json length:len];
			NSDictionary *change = [NSJSONSerialization JSONObjectWithData:data options:0 error:NULL];
			if (![change isKindOfClass:[NSDictionary class]]) {
				return;
			}
			NSUbiquitousKeyValueStore *kv = store();
			@try {
				NSDictionary *set = [change objectForKey:@"set"];
				if ([set isKindOfClass:[NSDictionary class]]) {
					for (NSString *key in set) {
						[kv setString:[set objectForKey:key] forKey:key];
					}
				}
				NSArray *gone = [change objectForKey:@"remove"];
				if ([gone isKindOfClass:[NSArray class]]) {
					for (NSString *key in gone) {
						[kv removeObjectForKey:key];
					}
				}
				ok = [kv synchronize] ? 1 : 0; // to disk, so that a quit right now loses nothing
			} @catch (NSException *e) {
				ok = 0;
			}
		}
	});
	return ok;
}

#import <CoreLocation/CoreLocation.h>
#include "native_darwin.h"

@interface DLLocator : NSObject <CLLocationManagerDelegate>
@property CLLocationManager *manager;
@property dispatch_semaphore_t done;
@property NSString *result;
@end

@implementation DLLocator
- (void)finish:(NSDictionary *)dict {
	if (self.result) return;
	self.result = [[NSString alloc] initWithData:[NSJSONSerialization dataWithJSONObject:dict options:0 error:NULL] encoding:NSUTF8StringEncoding];
	dispatch_semaphore_signal(self.done);
}
- (void)locationManagerDidChangeAuthorization:(CLLocationManager *)m {
	CLAuthorizationStatus s = m.authorizationStatus;
	if (s == kCLAuthorizationStatusNotDetermined) return;
	if (s == kCLAuthorizationStatusDenied || s == kCLAuthorizationStatusRestricted) return [self finish:@{@"error" : @"denied"}];
	[m requestLocation];
}
- (void)locationManager:(CLLocationManager *)m didUpdateLocations:(NSArray<CLLocation *> *)locations {
	CLLocation *where = locations.lastObject;
	[[CLGeocoder new] reverseGeocodeLocation:where completionHandler:^(NSArray<CLPlacemark *> *marks, NSError *error) {
		CLPlacemark *p = marks.firstObject;
		NSString *name = p.locality ?: p.name ?: @"Minha localização";
		if (p.administrativeArea.length) name = [name stringByAppendingFormat:@", %@", p.administrativeArea];
		[self finish:@{@"lat" : @(where.coordinate.latitude), @"lon" : @(where.coordinate.longitude), @"name" : name}];
	}];
}
- (void)locationManager:(CLLocationManager *)m didFailWithError:(NSError *)error {
	[self finish:@{@"error" : error.code == kCLErrorDenied ? @"denied" : @"failed"}];
}
@end

// Bloqueia até a resposta (teto de 30 s): chamar fora da main thread. JSON {lat,lon,name} ou {error}. Liberar com free.
char *dlLocate(void) {
	DLLocator *locator = [DLLocator new];
	locator.done = dispatch_semaphore_create(0);
	dispatch_async(dispatch_get_main_queue(), ^{
		locator.manager = [CLLocationManager new];
		locator.manager.delegate = locator;
		locator.manager.desiredAccuracy = kCLLocationAccuracyKilometer; // cidade basta
		if (locator.manager.authorizationStatus == kCLAuthorizationStatusNotDetermined) {
			[locator.manager requestWhenInUseAuthorization];
		} else {
			[locator locationManagerDidChangeAuthorization:locator.manager];
		}
	});
	if (dispatch_semaphore_wait(locator.done, dispatch_time(DISPATCH_TIME_NOW, 30 * NSEC_PER_SEC))) return strdup("{\"error\":\"timeout\"}");
	return strdup(locator.result.UTF8String);
}

#import <EventKit/EventKit.h>
#include <string.h>
#include "native_darwin.h"

// 0 ainda não perguntamos, 1 liberado, 2 negado ou restrito
int dlCalendarAccess(void) {
	EKAuthorizationStatus status = [EKEventStore authorizationStatusForEntityType:EKEntityTypeEvent];
	if (status == EKAuthorizationStatusNotDetermined) return 0;
	if (@available(macOS 14.0, *)) return status == EKAuthorizationStatusFullAccess ? 1 : 2;
	return status == EKAuthorizationStatusAuthorized ? 1 : 2;
}

// bloqueia até o usuário responder (teto de 120 s): chamar fora da main thread
void dlCalendarRequestAccess(void) {
	@autoreleasepool {
		EKEventStore *store = [EKEventStore new];
		dispatch_semaphore_t done = dispatch_semaphore_create(0);
		void (^completion)(BOOL, NSError *) = ^(BOOL granted, NSError *error) { dispatch_semaphore_signal(done); };
		if (@available(macOS 14.0, *)) {
			[store requestFullAccessToEventsWithCompletion:completion];
		} else {
			[store requestAccessToEntityType:EKEntityTypeEvent completion:completion];
		}
		dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, 120 * NSEC_PER_SEC));
	}
}

// JSON dos eventos, por início; NULL sem permissão. Liberar com free.
char *dlCalendarEvents(long long start, long long end) {
	@autoreleasepool {
		if (dlCalendarAccess() != 1 || end <= start) return NULL;
		// store novo por chamada: vê as mudanças mais recentes do Calendário
		EKEventStore *store = [EKEventStore new];
		NSPredicate *predicate = [store predicateForEventsWithStartDate:[NSDate dateWithTimeIntervalSince1970:start / 1000.0]
		                                                        endDate:[NSDate dateWithTimeIntervalSince1970:end / 1000.0]
		                                                      calendars:nil];
		NSArray<EKEvent *> *found = [[store eventsMatchingPredicate:predicate] sortedArrayUsingSelector:@selector(compareStartDateWithEvent:)];
		NSMutableArray *out = [NSMutableArray array];
		for (EKEvent *e in found) {
			[out addObject:@{
				@"id" : e.eventIdentifier ?: @"",
				@"title" : e.title ?: @"",
				@"start" : @((long long)(e.startDate.timeIntervalSince1970 * 1000)),
				@"end" : @((long long)(e.endDate.timeIntervalSince1970 * 1000)),
				@"allDay" : @((BOOL)e.allDay),
				@"calendar" : e.calendar.title ?: @"",
				@"location" : e.location.length ? e.location : NSNull.null,
			}];
		}
		NSData *data = [NSJSONSerialization dataWithJSONObject:out options:0 error:nil];
		if (!data) return NULL;
		return strndup(data.bytes, data.length);
	}
}

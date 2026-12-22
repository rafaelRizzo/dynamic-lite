#import <Foundation/Foundation.h>
#include <sqlite3.h>
#include "native_darwin.h"

// Lê o banco de notificações do macOS (só leitura). `after` < 0 só descobre o último id.
// Devolve JSON {"max":N,"items":[{"id","app","title","body"}]} ou NULL se não conseguiu abrir. Liberar com free.
char *dlNotifications(const char *path, long long after) {
	@autoreleasepool {
		sqlite3 *db = NULL;
		if (sqlite3_open_v2(path, &db, SQLITE_OPEN_READONLY, NULL) != SQLITE_OK) {
			sqlite3_close(db);
			return NULL;
		}
		sqlite3_busy_timeout(db, 500);
		long long max = after < 0 ? 0 : after;
		NSMutableArray *items = [NSMutableArray array];
		sqlite3_stmt *st = NULL;
		const char *sql = "SELECT r.rec_id, a.identifier, r.data FROM record r JOIN app a ON a.app_id = r.app_id WHERE r.rec_id > ? ORDER BY r.rec_id LIMIT 300";
		if (after < 0) sql = "SELECT max(rec_id), NULL, NULL FROM record";
		if (sqlite3_prepare_v2(db, sql, -1, &st, NULL) != SQLITE_OK) {
			sqlite3_close(db);
			return NULL;
		}
		if (after >= 0) sqlite3_bind_int64(st, 1, after);
		while (sqlite3_step(st) == SQLITE_ROW) {
			long long recID = sqlite3_column_int64(st, 0);
			max = MAX(max, recID);
			if (after < 0) continue;
			const char *app = (const char *)sqlite3_column_text(st, 1);
			NSData *blob = [NSData dataWithBytes:sqlite3_column_blob(st, 2) length:sqlite3_column_bytes(st, 2)];
			id plist = [NSPropertyListSerialization propertyListWithData:blob options:NSPropertyListImmutable format:NULL error:NULL];
			NSDictionary *req = [plist isKindOfClass:NSDictionary.class] ? plist[@"req"] : nil;
			if (!app || ![req isKindOfClass:NSDictionary.class]) continue;
			NSString *title = [req[@"titl"] isKindOfClass:NSString.class] ? req[@"titl"] : @"";
			NSString *sub = [req[@"subt"] isKindOfClass:NSString.class] ? req[@"subt"] : @"";
			NSString *body = [req[@"body"] isKindOfClass:NSString.class] ? req[@"body"] : @"";
			// grupo: título = grupo, subtítulo = quem escreveu
			if (sub.length) body = [NSString stringWithFormat:@"%@: %@", sub, body];
			[items addObject:@{@"id" : @(recID), @"app" : @(app), @"title" : title, @"body" : body}];
		}
		sqlite3_finalize(st);
		sqlite3_close(db);
		NSData *json = [NSJSONSerialization dataWithJSONObject:@{@"max" : @(max), @"items" : items} options:0 error:NULL];
		return json ? strdup((const char *)[[[NSString alloc] initWithData:json encoding:NSUTF8StringEncoding] UTF8String]) : NULL;
	}
}

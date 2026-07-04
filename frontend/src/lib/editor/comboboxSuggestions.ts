// Suggestion catalogs for FormEditor combobox inputs. Rendered via
// native <datalist> — user can pick from the list OR type anything
// custom.

export const HTTP_HEADER_NAMES = [
	'Accept',
	'Accept-Encoding',
	'Accept-Language',
	'Authorization',
	'Cache-Control',
	'Content-Type',
	'Cookie',
	'If-Match',
	'If-None-Match',
	'Origin',
	'Referer',
	'User-Agent',
	'X-CSRF-Token',
	'X-Forwarded-For',
	'X-Requested-With',
];

// Value suggestions keyed by header name (lowercased). Not every
// header gets suggestions — for headers absent from this map,
// headerValuesFor returns [] and the value input just becomes a
// plain text field.
export const HTTP_HEADER_VALUES: Record<string, string[]> = {
	'content-type': [
		'application/json',
		'application/x-www-form-urlencoded',
		'application/xml',
		'multipart/form-data',
		'text/plain',
		'text/html',
		'text/csv',
	],
	accept: [
		'application/json',
		'application/xml',
		'text/html',
		'text/plain',
		'*/*',
	],
	authorization: [
		'Bearer ${vars.access_token}',
		'Bearer ${vars.token}',
		'Basic ${vars.basic_auth}',
		'Bearer ${global.static_token}',
	],
	'cache-control': [
		'no-cache',
		'no-store',
		'must-revalidate',
		'private',
		'public, max-age=3600',
	],
	'x-requested-with': ['XMLHttpRequest'],
	'user-agent': ['UATron/1.0', 'Mozilla/5.0 (compatible; UATron)'],
};

export function headerValuesFor(name: string): string[] {
	return HTTP_HEADER_VALUES[name.trim().toLowerCase()] ?? [];
}

export const COMMON_ENV_KEYS = [
	'PATH',
	'HOME',
	'USER',
	'LANG',
	'TZ',
	'NODE_ENV',
	'DEBUG',
	'HTTP_PROXY',
	'HTTPS_PROXY',
	'NO_PROXY',
];

export const COMMON_EXEC = [
	'/bin/sh',
	'/bin/bash',
	'/bin/echo',
	'/bin/ping',
	'/usr/bin/curl',
	'/usr/bin/env',
	'/usr/bin/node',
	'/usr/bin/git',
];

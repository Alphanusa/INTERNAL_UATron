import type { Input, EnvView } from '$lib/bindings/github.com/alphanusa/uatron';

// A global "needs input" when the declaration marks it required or
// sensitive AND the env's stored value is blank. Blank covers null,
// undefined, and the empty string — the shapes the reseed default
// path emits when the user hasn't filled a fresh key yet.
export function needsInput(decl: Input, value: unknown): boolean {
	if (!decl.required && !decl.sensitive) return false;
	if (value === undefined || value === null) return true;
	if (typeof value === 'string' && value.trim() === '') return true;
	return false;
}

// Returns the list of global keys in decl that the given env still
// needs the tester to fill.
export function envDriftKeys(
	decl: Record<string, Input>,
	envGlobal: Record<string, unknown>,
): string[] {
	const keys: string[] = [];
	for (const [name, d] of Object.entries(decl)) {
		if (needsInput(d, envGlobal[name])) keys.push(name);
	}
	return keys;
}

export function envDriftCount(
	decl: Record<string, Input>,
	env: EnvView,
): number {
	return envDriftKeys(decl, env.global as Record<string, unknown>).length;
}

// Hand-written binding stub for the UATron backend.
// `wails3 dev` / `wails3 generate bindings` will overwrite this file with
// generated $Call.ByID(...) calls — the shape here matches so imports in
// +page.svelte keep working before the first generate pass.

// eslint-disable-next-line @typescript-eslint/ban-ts-comment
// @ts-ignore: types provided at runtime by the wails plugin.
import { Call as $Call, CancellablePromise as $CancellablePromise } from "@wailsio/runtime";

export interface Input {
	type: string;
	default?: unknown;
	description?: string;
	sensitive?: boolean;
	options?: string[];
	required?: boolean;
}

export interface HTTPConfig {
	timeout: number; // Go time.Duration → nanoseconds
}

export interface ConfigBlock {
	http: HTTPConfig;
	global: Record<string, Input>;
}

export interface HTTPSpec {
	method: string;
	url: string;
	headers?: Record<string, string>;
	body?: unknown;
}

export interface CommandSpec {
	exec: string;
	args?: string[];
	cwd?: string;
	env?: Record<string, string>;
	stdin?: string;
}

export interface Test {
	id: string;
	name: string;
	module?: string;
	description?: string;
	preconditions?: string[];
	steps?: string[];
	expected?: string;
	params?: Record<string, Input>;
	mode: string; // "http" | "command"
	http?: HTTPSpec;
	command?: CommandSpec;
	pre_script?: string;
	post_script?: string;
}

export interface Chain {
	name: string;
	params?: Record<string, Input>;
	vars?: Record<string, Input>;
	tests: Test[];
}

export interface Config {
	version: string;
	name: string;
	config: ConfigBlock;
	chains: Chain[];
}

export interface LintIssue {
	path: string;
	line: number;
	col: number;
	message: string;
	severity: "error" | "warning";
	rule: string;
}

export interface ParseError {
	path: string;
	line: number;
	col: number;
	reason: string;
	annotated?: string;
}

export interface LoadResult {
	path: string;
	model?: Config;
	source?: string;
	lint: LintIssue[];
	error?: ParseError;
}

export function Ping(): $CancellablePromise<string> {
	return $Call.ByName("main.AppService.Ping");
}

export function LoadYAML(path: string): $CancellablePromise<LoadResult> {
	return $Call.ByName("main.AppService.LoadYAML", path);
}

export function WatchYAML(path: string): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.WatchYAML", path);
}

export function UnwatchYAML(): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.UnwatchYAML");
}

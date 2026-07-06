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

// ---------------- Run-time types ------------------------------------------

export interface HTTPResult {
	status: number;
	status_text: string;
	headers: Record<string, string[]>;
	body: string;
	json?: unknown;
	duration_ms: number;
}

export interface CommandResult {
	exit_code: number;
	stdout: string;
	stderr: string;
	duration_ms: number;
}

export interface RunError {
	stage: string; // template | start | wait | io | network
	reason: string;
}

export interface ScriptReport {
	log_lines: string[];
	threw?: boolean;
	err?: string;
}

export interface TestReport {
	chain_index: number;
	test_index: number;
	test_id: string;
	test_name: string;
	mode: string;
	http?: HTTPResult;
	command?: CommandResult;
	exec_error?: RunError;
	pre_script?: ScriptReport;
	post_script?: ScriptReport;
	params: Record<string, unknown>;
	vars_after: Record<string, unknown>;
	duration_ms: number;
}

export interface ChainReport {
	chain_index: number;
	name: string;
	tests: TestReport[];
	vars_after: Record<string, unknown>;
}

export interface RunReport {
	chains: ChainReport[];
}

export interface Verdict {
	value: string; // "" | "pass" | "failed" | "skip"
	note: string;
	at: string; // RFC3339 timestamp
}

export interface EnvView {
	id: string;
	name: string;
	global: Record<string, unknown>;
}

export interface RecentFile {
	path: string;
	opened_at: string;
}

export interface SnippetView {
	id: string;
	name: string;
	description: string;
	created_at: string;
}

export interface ExportResult {
	filename: string;
	content: string;
}

export interface LayoutPrefs {
	build_left_frac: number;
	run_left_frac: number;
	drawer_height: number;
}

export interface SessionState {
	chain_params: Record<number, Record<string, unknown>>;
	verdicts: Record<number, Record<number, Verdict>>;
	vars: Record<number, Record<string, unknown>>;
	reports: Record<number, Record<number, TestReport>>;
	global: Record<string, unknown>;
	env_name: string;
	env_id: string;
	envs: EnvView[];
	global_decl: Record<string, Input>;
	dirty: boolean;
	cached_in: "project" | "userdata";
	path: string;
	layout: LayoutPrefs;
}

export interface LogEvent {
	chain_index: number;
	test_index: number;
	phase: string;
	kind: string;
	message: string;
	ts: number;
}

// ---------------- Binding stubs ------------------------------------------

export function Ping(): $CancellablePromise<string> {
	return $Call.ByName("main.AppService.Ping");
}

export function LoadYAML(path: string): $CancellablePromise<LoadResult> {
	return $Call.ByName("main.AppService.LoadYAML", path);
}

export function NewProject(path: string): $CancellablePromise<LoadResult> {
	return $Call.ByName("main.AppService.NewProject", path);
}

export function ParseBuffer(source: string): $CancellablePromise<LoadResult> {
	return $Call.ByName("main.AppService.ParseBuffer", source);
}

export function SaveSource(source: string): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.SaveSource", source);
}

export function PatchTestField(
	chainIdx: number,
	testIdx: number,
	subPath: string,
	valueJSON: string,
): $CancellablePromise<LoadResult> {
	return $Call.ByName("main.AppService.PatchTestField", chainIdx, testIdx, subPath, valueJSON);
}

export function PatchTestMode(
	chainIdx: number,
	testIdx: number,
	newMode: string,
): $CancellablePromise<LoadResult> {
	return $Call.ByName("main.AppService.PatchTestMode", chainIdx, testIdx, newMode);
}

export function PatchChainField(
	chainIdx: number,
	subPath: string,
	valueJSON: string,
): $CancellablePromise<LoadResult> {
	return $Call.ByName("main.AppService.PatchChainField", chainIdx, subPath, valueJSON);
}

export function AddChain(name: string): $CancellablePromise<LoadResult> {
	return $Call.ByName("main.AppService.AddChain", name);
}

export function DeleteChain(chainIdx: number): $CancellablePromise<LoadResult> {
	return $Call.ByName("main.AppService.DeleteChain", chainIdx);
}

export function AddTest(
	chainIdx: number,
	id: string,
	name: string,
): $CancellablePromise<LoadResult> {
	return $Call.ByName("main.AppService.AddTest", chainIdx, id, name);
}

export function DeleteTest(
	chainIdx: number,
	testIdx: number,
): $CancellablePromise<LoadResult> {
	return $Call.ByName("main.AppService.DeleteTest", chainIdx, testIdx);
}

export function Snippets(): $CancellablePromise<SnippetView[]> {
	return $Call.ByName("main.AppService.Snippets");
}

export function SaveTestAsSnippet(
	chainIdx: number,
	testIdx: number,
	name: string,
	description: string,
): $CancellablePromise<SnippetView> {
	return $Call.ByName("main.AppService.SaveTestAsSnippet", chainIdx, testIdx, name, description);
}

export function InsertSnippet(
	chainIdx: number,
	snippetID: string,
): $CancellablePromise<LoadResult> {
	return $Call.ByName("main.AppService.InsertSnippet", chainIdx, snippetID);
}

export function DeleteSnippet(id: string): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.DeleteSnippet", id);
}

export function Export(redact: boolean): $CancellablePromise<ExportResult> {
	return $Call.ByName("main.AppService.Export", redact);
}

export function WatchYAML(path: string): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.WatchYAML", path);
}

export function UnwatchYAML(): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.UnwatchYAML");
}

export function SessionState(): $CancellablePromise<SessionState> {
	return $Call.ByName("main.AppService.SessionState");
}

export function SetChainParam(ci: number, name: string, value: unknown): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.SetChainParam", ci, name, value);
}

export function SetVerdict(ci: number, ti: number, value: string, note: string): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.SetVerdict", ci, ti, value, note);
}

export function RunTest(ci: number, ti: number): $CancellablePromise<TestReport> {
	return $Call.ByName("main.AppService.RunTest", ci, ti);
}

export function RunChain(ci: number): $CancellablePromise<ChainReport> {
	return $Call.ByName("main.AppService.RunChain", ci);
}

export function RunFrom(ci: number, ti: number): $CancellablePromise<ChainReport> {
	return $Call.ByName("main.AppService.RunFrom", ci, ti);
}

export function RunAll(): $CancellablePromise<RunReport> {
	return $Call.ByName("main.AppService.RunAll");
}

export function ResetChain(ci: number): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.ResetChain", ci);
}

export function ResetAll(): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.ResetAll");
}

export function Environments(): $CancellablePromise<EnvView[]> {
	return $Call.ByName("main.AppService.Environments");
}

export function ActiveEnvID(): $CancellablePromise<string> {
	return $Call.ByName("main.AppService.ActiveEnvID");
}

export function SetActiveEnv(id: string): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.SetActiveEnv", id);
}

export function CreateEnv(name: string): $CancellablePromise<EnvView> {
	return $Call.ByName("main.AppService.CreateEnv", name);
}

export function RenameEnv(id: string, name: string): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.RenameEnv", id, name);
}

export function DeleteEnv(id: string): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.DeleteEnv", id);
}

export function SetEnvGlobal(id: string, key: string, value: unknown): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.SetEnvGlobal", id, key, value);
}

export function SaveYAML(): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.SaveYAML");
}

export function SaveYAMLAs(path: string): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.SaveYAMLAs", path);
}

export function DocDirty(): $CancellablePromise<boolean> {
	return $Call.ByName("main.AppService.DocDirty");
}

export function RecentFiles(): $CancellablePromise<RecentFile[]> {
	return $Call.ByName("main.AppService.RecentFiles");
}

export function ForgetRecent(path: string): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.ForgetRecent", path);
}

export function SaveLayoutPrefs(p: LayoutPrefs): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.SaveLayoutPrefs", p);
}

export function OpenFileDialog(): $CancellablePromise<string> {
	return $Call.ByName("main.AppService.OpenFileDialog");
}

export function SaveFileDialogAs(): $CancellablePromise<string> {
	return $Call.ByName("main.AppService.SaveFileDialogAs");
}

export function OpenDevTools(): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.OpenDevTools");
}

export function Quit(): $CancellablePromise<void> {
	return $Call.ByName("main.AppService.Quit");
}

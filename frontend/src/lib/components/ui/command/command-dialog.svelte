<script lang="ts">
	import { Dialog as DialogPrimitive } from 'bits-ui';
	import type { Snippet } from 'svelte';
	import * as Dialog from '$lib/components/ui/dialog/index.js';
	import Command from './command.svelte';

	let {
		open = $bindable(false),
		onOpenChange,
		title = 'Command Palette',
		description = 'Search for a command to run...',
		children,
		...restProps
	}: DialogPrimitive.RootProps & {
		title?: string;
		description?: string;
		children?: Snippet;
	} = $props();
</script>

<Dialog.Root bind:open {onOpenChange} {...restProps}>
	<Dialog.Header class="sr-only">
		<Dialog.Title>{title}</Dialog.Title>
		<Dialog.Description>{description}</Dialog.Description>
	</Dialog.Header>
	<Dialog.Content class="overflow-hidden p-0">
		<Command
			class="[&_[data-slot=command-input-wrapper]_svg]:h-5 [&_[data-slot=command-input-wrapper]_svg]:w-5 [&_[data-slot=command-input]]:h-12 [&_[data-slot=command-item]]:px-2 [&_[data-slot=command-item]_svg]:h-5 [&_[data-slot=command-item]_svg]:w-5 [&_[data-slot=command-group]:not([hidden])_~[data-slot=command-group]]:pt-0 [&_[data-slot=command-group]]:px-2 [&_[data-slot=command-input-wrapper]]:h-12"
		>
			{@render children?.()}
		</Command>
	</Dialog.Content>
</Dialog.Root>

<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { attachHLS } from '#lib/core/trailer/hls-player.ts';
	import { nativeHLS } from '#lib/core/trailer/autoplay.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import Button from '#lib/ui/Button.svelte';
	import { vietnamAssetUrl, type VietnamStreamSession } from './vietnam.ts';

	let {
		session,
		canSaveServer = false,
		saving = false,
		onclose,
		onsave
	}: {
		session: VietnamStreamSession | null;
		canSaveServer?: boolean;
		saving?: boolean;
		onclose: () => void;
		onsave?: () => void;
	} = $props();

	let dialog = $state<HTMLDialogElement>();
	let video = $state<HTMLVideoElement>();
	let playError = $state('');

	$effect(() => {
		if (!dialog) return;
		if (session && !dialog.open) {
			dialog.showModal();
		} else if (!session && dialog.open) {
			dialog.close();
		}
	});

	$effect(() => {
		const cur = session;
		const el = video;
		playError = '';
		if (!cur || !el) return;

		let stopped = false;
		let cleanup: (() => void) | undefined;
		const url = vietnamAssetUrl(cur.manifest_url);

		const onErr = () => {
			if (!stopped) playError = t('discover.vietnam.streamError');
		};
		el.addEventListener('error', onErr);

		void attachHLS(el, url, nativeHLS(), 0, 2160, 720)
			.then((fn) => {
				if (stopped) {
					fn();
					return;
				}
				cleanup = fn;
				void el.play().catch(() => {});
			})
			.catch(() => {
				if (!stopped) playError = t('discover.vietnam.streamError');
			});

		return () => {
			stopped = true;
			el.removeEventListener('error', onErr);
			cleanup?.();
		};
	});

	function handleCancel(e: Event) {
		e.preventDefault();
		onclose();
	}

	function handleBackdropClick(e: MouseEvent) {
		if (e.target === dialog) onclose();
	}
</script>

<dialog class="vn-player-dialog" bind:this={dialog} oncancel={handleCancel} onclick={handleBackdropClick} aria-label={session?.title ?? t('discover.vietnam.watch')}>
	{#if session}
		<div class="vn-player-shell">
			<header class="vn-player-head">
				<div class="vn-player-title">
					<h2>{session.title}</h2>
					{#if session.episode}
						<span class="vn-ep-badge">{session.episode}</span>
					{/if}
				</div>
				<IconButton icon="x" label={t('discover.vietnam.closePlayer')} onclick={onclose} />
			</header>

			<div class="vn-video-stage">
				<!-- svelte-ignore a11y_media_has_caption -->
				<video bind:this={video} class="vn-video" controls playsinline autoplay preload="auto"></video>
				{#if playError}
					<div class="vn-play-err" role="alert">
						<Icon name="alert" size={20} />
						<span>{playError}</span>
					</div>
				{/if}
			</div>

			<footer class="vn-player-foot">
				{#if canSaveServer && onsave}
					<Button variant="primary" icon="downloader" disabled={saving} onclick={onsave}>
						{saving ? t('discover.vietnam.saving') : t('discover.vietnam.saveServer')}
					</Button>
				{/if}
				<a class="vn-dl-link" href={vietnamAssetUrl(session.download_url)} download={session.filename}>
					<Icon name="download" size={16} />
					<span>{t('discover.vietnam.downloadFile')}</span>
				</a>
			</footer>
		</div>
	{/if}
</dialog>

<style>
	.vn-player-dialog {
		width: min(1040px, calc(100vw - 24px));
		max-width: 100vw;
		max-height: calc(100dvh - 24px);
		margin: auto;
		padding: 0;
		border: 1px solid var(--line-strong);
		border-radius: 16px;
		background: var(--surface-1);
		color: var(--text);
		box-shadow: var(--shadow-modal);
		overflow: hidden;
	}
	.vn-player-dialog::backdrop {
		background: rgb(0 0 0 / 0.8);
		backdrop-filter: blur(8px);
	}
	.vn-player-shell {
		display: flex;
		flex-direction: column;
		max-height: calc(100dvh - 24px);
	}
	.vn-player-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		padding: 12px 16px;
		border-bottom: 1px solid var(--line);
	}
	.vn-player-title {
		display: flex;
		align-items: center;
		gap: 8px;
		min-width: 0;
	}
	.vn-player-title h2 {
		margin: 0;
		font-size: var(--text-md);
		font-weight: 600;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.vn-ep-badge {
		flex-shrink: 0;
		padding: 2px 8px;
		border-radius: 999px;
		background: var(--surface-2);
		border: 1px solid var(--line);
		color: var(--text-muted);
		font-size: var(--text-xs);
		font-weight: 600;
	}
	.vn-video-stage {
		position: relative;
		width: 100%;
		aspect-ratio: 16 / 9;
		background: #000;
		display: grid;
		place-items: center;
	}
	.vn-video {
		width: 100%;
		height: 100%;
		max-height: 70dvh;
		background: #000;
	}
	.vn-play-err {
		position: absolute;
		inset: auto 16px 16px;
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 10px 14px;
		border-radius: 10px;
		background: rgb(20 20 24 / 0.92);
		border: 1px solid var(--line-strong);
		color: #fff;
		font-size: var(--text-sm);
	}
	.vn-player-foot {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: flex-end;
		gap: 10px;
		padding: 12px 16px calc(12px + env(safe-area-inset-bottom, 0px));
		border-top: 1px solid var(--line);
	}
	.vn-dl-link {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: 8px;
		min-height: 40px;
		padding: 0 14px;
		border-radius: var(--r-btn);
		border: 1px solid var(--line-strong);
		background: var(--surface-2);
		color: var(--text);
		font-size: var(--text-sm);
		font-weight: 600;
		text-decoration: none;
	}
	.vn-dl-link:hover {
		background: var(--surface-3, var(--surface-2));
	}
	@media (max-width: 767px) {
		.vn-player-dialog {
			width: 100vw;
			max-height: 100dvh;
			border-radius: 0;
			border: 0;
		}
		.vn-player-shell {
			max-height: 100dvh;
		}
		.vn-player-foot {
			justify-content: stretch;
		}
		.vn-dl-link {
			flex: 1;
			min-height: 44px;
		}
	}
</style>

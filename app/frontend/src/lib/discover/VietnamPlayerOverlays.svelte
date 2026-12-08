<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import Button from '#lib/ui/Button.svelte';
	import { formatVietnamTime, type VietnamStreamSession } from './vietnam.ts';
	import type { VietnamResolutionInfo } from './vietnam-hls.ts';

	let {
		session,
		title = '',
		paused = true,
		loading = false,
		buffering = false,
		effectiveError = '',
		savedAtTime = 0,
		resolution = null,
		seekFlash = null,
		resumedBanner = 0,
		showUpNext = false,
		nextCountdown = null,
		nextLabel = '',
		ontoggleplay,
		onskip,
		onstartover,
		onretry,
		onplaynext,
		oncancelnext
	}: {
		session: VietnamStreamSession | null;
		title?: string;
		paused: boolean;
		loading: boolean;
		buffering: boolean;
		effectiveError: string;
		savedAtTime: number;
		resolution: VietnamResolutionInfo | null;
		seekFlash: { side: 'left' | 'right'; delta: number; seq: number } | null;
		resumedBanner: number;
		showUpNext: boolean;
		nextCountdown: number | null;
		nextLabel?: string;
		ontoggleplay: () => void;
		onskip: (delta: number) => void;
		onstartover: () => void;
		onretry?: () => void;
		onplaynext: () => void;
		oncancelnext: () => void;
	} = $props();
</script>

<div class="vp-top-hud">
	<div class="vp-top-left">
		{#if title}
			<span class="vp-top-title">{title}</span>
		{/if}
		{#if session?.episode}
			<span class="vp-badge">{session.episode}</span>
		{/if}
	</div>
	<div class="vp-top-right">
		{#if savedAtTime > 5}
			<span class="vp-badge vp-saved">
				✓ {t('discover.vietnam.progressSaved', { time: formatVietnamTime(savedAtTime) })}
			</span>
		{/if}
		{#if resolution}
			<span class="vp-badge" class:is-4k={resolution.is4K}>{resolution.label}</span>
		{/if}
	</div>
</div>

{#if seekFlash}
	<div class="vp-flash" class:left={seekFlash.side === 'left'} class:right={seekFlash.side === 'right'}>
		<span>{seekFlash.delta > 0 ? `+${seekFlash.delta}s` : `${seekFlash.delta}s`}</span>
	</div>
{/if}

{#if resumedBanner > 5 && !effectiveError}
	<div class="vp-resume-pill">
		<span>{t('discover.vietnam.resumedFrom', { time: formatVietnamTime(resumedBanner) })}</span>
		<button type="button" class="vp-resume-reset" onclick={onstartover}>
			{t('discover.vietnam.startOver')}
		</button>
	</div>
{/if}

{#if (loading || buffering) && !effectiveError}
	<div class="vp-center-busy" aria-live="polite">
		<span class="vp-spinner" aria-hidden="true"></span>
		{#if loading}
			<span>{t('discover.vietnam.preparing')}</span>
		{/if}
	</div>
{:else if !effectiveError && session}
	<!-- svelte-ignore a11y_click_events_have_key_events -->
	<!-- svelte-ignore a11y_no_static_element_interactions -->
	<div class="vp-center-controls" onclick={(e) => e.stopPropagation()}>
		<button type="button" class="vp-fab-sm" aria-label={t('discover.vietnam.rewind10')} onclick={() => onskip(-10)}>
			<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
				<path d="M3 12a9 9 0 1 0 3-6.7L3 8" />
				<path d="M3 3v5h5" />
				<text x="12" y="15" text-anchor="middle" fill="currentColor" stroke="none" font-size="7.5" font-weight="700">10</text>
			</svg>
		</button>
		<button type="button" class="vp-fab" aria-label={paused ? t('discover.vietnam.play') : t('discover.vietnam.pause')} onclick={ontoggleplay}>
			{#if paused}
				<svg viewBox="0 0 24 24" width="30" height="30" fill="currentColor" aria-hidden="true">
					<path d="M8 5.14v13.72a1 1 0 0 0 1.53.85l11-6.86a1 1 0 0 0 0-1.7l-11-6.86A1 1 0 0 0 8 5.14z" />
				</svg>
			{:else}
				<svg viewBox="0 0 24 24" width="30" height="30" fill="currentColor" aria-hidden="true">
					<rect x="6" y="5" width="4.5" height="14" rx="1.2" />
					<rect x="13.5" y="5" width="4.5" height="14" rx="1.2" />
				</svg>
			{/if}
		</button>
		<button type="button" class="vp-fab-sm" aria-label={t('discover.vietnam.forward10')} onclick={() => onskip(10)}>
			<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
				<path d="M21 12a9 9 0 1 1-3-6.7L21 8" />
				<path d="M21 3v5h-5" />
				<text x="12" y="15" text-anchor="middle" fill="currentColor" stroke="none" font-size="7.5" font-weight="700">10</text>
			</svg>
		</button>
	</div>
{/if}

{#if effectiveError}
	<div class="vp-error" role="alert">
		<div class="vp-err-row">
			<Icon name="alert" size={22} />
			<span>{effectiveError}</span>
		</div>
		{#if onretry}
			<Button size="sm" variant="primary" onclick={onretry}>{t('discover.vietnam.retry')}</Button>
		{/if}
	</div>
{/if}

{#if showUpNext && !effectiveError}
	<!-- svelte-ignore a11y_click_events_have_key_events -->
	<!-- svelte-ignore a11y_no_static_element_interactions -->
	<div class="vp-upnext" onclick={(e) => e.stopPropagation()}>
		<div class="vp-upnext-meta">
			<span class="vp-upnext-kicker">
				{nextCountdown !== null ? t('discover.vietnam.upNextIn', { sec: nextCountdown }) : t('discover.vietnam.upNext')}
			</span>
			<strong>{nextLabel || t('discover.vietnam.nextEp')}</strong>
		</div>
		<div class="vp-upnext-actions">
			<Button size="sm" variant="primary" onclick={onplaynext}>
				{t('discover.vietnam.playNow')}
			</Button>
			<button type="button" class="vp-upnext-cancel" onclick={oncancelnext}>
				{t('discover.vietnam.cancel')}
			</button>
		</div>
	</div>
{/if}

<style>
	.vp-top-hud {
		position: absolute;
		inset: 0 0 auto 0;
		z-index: 3;
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 10px;
		padding: 12px 14px 28px;
		background: linear-gradient(to bottom, rgb(0 0 0 / 0.8) 0%, rgb(0 0 0 / 0.35) 60%, transparent 100%);
		color: #fff;
		pointer-events: none;
		transition: opacity 0.22s ease;
	}
	.vp-top-left,
	.vp-top-right {
		display: flex;
		align-items: center;
		gap: 8px;
		min-width: 0;
	}
	.vp-top-title {
		font-size: var(--text-sm);
		font-weight: 700;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
		text-shadow: 0 1px 4px rgb(0 0 0 / 0.7);
	}
	.vp-badge {
		flex-shrink: 0;
		padding: 3px 9px;
		border-radius: 999px;
		background: rgb(255 255 255 / 0.14);
		border: 1px solid rgb(255 255 255 / 0.2);
		backdrop-filter: blur(8px);
		font-size: 11px;
		font-weight: 700;
		color: #fff;
		white-space: nowrap;
	}
	.vp-badge.is-4k {
		background: color-mix(in srgb, var(--accent-fill, #e50914) 70%, transparent);
		border-color: rgb(255 255 255 / 0.35);
	}
	.vp-badge.vp-saved {
		background: rgb(18 128 74 / 0.55);
		border-color: rgb(92 224 156 / 0.45);
	}
	.vp-center-controls {
		position: absolute;
		top: 50%;
		left: 50%;
		z-index: 3;
		display: flex;
		align-items: center;
		gap: 22px;
		transform: translate(-50%, -50%);
		transition: opacity 0.22s ease, transform 0.22s ease;
	}
	.vp-fab,
	.vp-fab-sm {
		display: grid;
		place-items: center;
		border: 1px solid rgb(255 255 255 / 0.22);
		border-radius: 999px;
		background: rgb(14 14 18 / 0.62);
		backdrop-filter: blur(10px);
		color: #fff;
		cursor: pointer;
		transition: transform 0.14s ease, background 0.14s ease;
	}
	.vp-fab {
		width: 64px;
		height: 64px;
	}
	.vp-fab-sm {
		width: 48px;
		height: 48px;
	}
	.vp-fab:hover,
	.vp-fab-sm:hover {
		background: rgb(24 24 30 / 0.85);
		transform: scale(1.06);
	}
	.vp-center-busy {
		position: absolute;
		inset: 0;
		z-index: 5;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 10px;
		background: rgb(0 0 0 / 0.42);
		color: #fff;
		font-size: var(--text-sm);
		pointer-events: none;
	}
	.vp-spinner {
		width: 38px;
		height: 38px;
		border-radius: 999px;
		border: 3px solid rgb(255 255 255 / 0.25);
		border-top-color: #fff;
		animation: vp-spin 0.75s linear infinite;
	}
	@keyframes vp-spin {
		to {
			transform: rotate(360deg);
		}
	}
	.vp-flash {
		position: absolute;
		top: 50%;
		z-index: 4;
		display: grid;
		place-items: center;
		width: 78px;
		height: 78px;
		border-radius: 999px;
		background: rgb(0 0 0 / 0.64);
		border: 1px solid rgb(255 255 255 / 0.22);
		color: #fff;
		font-size: 16px;
		font-weight: 800;
		transform: translateY(-50%);
		pointer-events: none;
		animation: vp-pop 0.6s ease-out forwards;
	}
	.vp-flash.left {
		left: 14%;
	}
	.vp-flash.right {
		right: 14%;
	}
	@keyframes vp-pop {
		0% {
			opacity: 0;
			transform: translateY(-50%) scale(0.8);
		}
		25% {
			opacity: 1;
			transform: translateY(-50%) scale(1.04);
		}
		100% {
			opacity: 0;
			transform: translateY(-50%) scale(1.12);
		}
	}
	.vp-resume-pill {
		position: absolute;
		top: 52px;
		left: 14px;
		z-index: 5;
		display: inline-flex;
		align-items: center;
		gap: 10px;
		padding: 6px 12px;
		border-radius: 999px;
		background: rgb(16 16 22 / 0.88);
		border: 1px solid rgb(255 255 255 / 0.2);
		backdrop-filter: blur(10px);
		color: #fff;
		font-size: 12px;
		font-weight: 600;
	}
	.vp-resume-reset {
		border: 0;
		border-radius: 999px;
		padding: 3px 9px;
		background: rgb(255 255 255 / 0.16);
		color: #fff;
		font: 600 11px/1.2 var(--font-ui);
		cursor: pointer;
	}
	.vp-error {
		position: absolute;
		inset: 0;
		z-index: 6;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 12px;
		padding: 20px;
		background: rgb(12 12 16 / 0.9);
		color: #fff;
		text-align: center;
	}
	.vp-err-row {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		max-width: 460px;
		font-size: var(--text-sm);
	}
	.vp-upnext {
		position: absolute;
		right: 16px;
		bottom: 78px;
		z-index: 6;
		display: flex;
		flex-direction: column;
		gap: 10px;
		min-width: 220px;
		max-width: min(300px, calc(100% - 32px));
		padding: 12px 14px;
		border-radius: 14px;
		border: 1px solid rgb(255 255 255 / 0.18);
		background: rgb(14 14 18 / 0.92);
		backdrop-filter: blur(12px);
		color: #fff;
		box-shadow: 0 12px 32px rgb(0 0 0 / 0.6);
	}
	.vp-upnext-meta {
		display: flex;
		flex-direction: column;
		gap: 2px;
	}
	.vp-upnext-kicker {
		font-size: 11px;
		color: rgb(255 255 255 / 0.68);
		font-weight: 600;
	}
	.vp-upnext-actions {
		display: flex;
		align-items: center;
		gap: 8px;
	}
	.vp-upnext-cancel {
		min-height: 32px;
		padding: 0 10px;
		border: 1px solid rgb(255 255 255 / 0.22);
		border-radius: 8px;
		background: transparent;
		color: #fff;
		font: 600 12px/1 var(--font-ui);
		cursor: pointer;
	}
	@media (max-width: 639px) {
		.vp-top-hud {
			padding: 8px 10px 20px;
		}
		.vp-badge.vp-saved {
			display: none;
		}
		.vp-center-controls {
			gap: 14px;
		}
		.vp-fab {
			width: 56px;
			height: 56px;
		}
		.vp-fab-sm {
			width: 44px;
			height: 44px;
		}
		.vp-upnext {
			bottom: 68px;
			right: 10px;
		}
	}
</style>

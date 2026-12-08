<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import Button from '#lib/ui/Button.svelte';
	import { vietnamAssetUrl, type VietnamStreamSession } from './vietnam.ts';
	import {
		attachVietnamHLS,
		type VietnamHLSHandle,
		type VietnamQualityLevel,
		type VietnamResolutionInfo
	} from './vietnam-hls.ts';

	let {
		session,
		poster = '',
		startTime = 0,
		loading = false,
		streamError = '',
		hasPrev = false,
		hasNext = false,
		switching = false,
		onprev,
		onnext,
		onretry,
		onprogress
	}: {
		session: VietnamStreamSession | null;
		poster?: string;
		startTime?: number;
		loading?: boolean;
		streamError?: string;
		hasPrev?: boolean;
		hasNext?: boolean;
		switching?: boolean;
		onprev?: () => void;
		onnext?: () => void;
		onretry?: () => void;
		onprogress?: (time: number, duration: number) => void;
	} = $props();

	let video = $state<HTMLVideoElement>();
	let playError = $state('');
	let levels = $state<VietnamQualityLevel[]>([]);
	let selectedLevel = $state(-1);
	let resolution = $state<VietnamResolutionInfo | null>(null);
	let hlsHandle: VietnamHLSHandle | null = null;

	const effectiveError = $derived(streamError || playError);

	$effect(() => {
		const cur = session;
		const el = video;
		const resumeAt = startTime > 5 ? Math.floor(startTime) : 0;
		playError = '';
		levels = [];
		selectedLevel = -1;
		resolution = null;
		hlsHandle = null;
		if (!cur || !el) return;

		let stopped = false;
		let handle: VietnamHLSHandle | null = null;
		let lastSaved = 0;
		const url = vietnamAssetUrl(cur.manifest_url);

		const report = (force = false) => {
			if (!onprogress || !el) return;
			const now = Date.now();
			if (!force && now - lastSaved < 3000) return;
			if (Number.isFinite(el.currentTime) && el.currentTime > 1) {
				lastSaved = now;
				onprogress(el.currentTime, Number.isFinite(el.duration) ? el.duration : 0);
			}
		};

		const onErr = () => {
			if (!stopped) playError = t('discover.vietnam.streamError');
		};
		const onTime = () => report(false);
		const onPause = () => report(true);
		const onEnded = () => {
			report(true);
			if (hasNext && onnext) onnext();
		};

		el.addEventListener('error', onErr);
		el.addEventListener('timeupdate', onTime);
		el.addEventListener('pause', onPause);
		el.addEventListener('ended', onEnded);

		void attachVietnamHLS(el, url, {
			startTime: resumeAt,
			onLevels(next) {
				if (!stopped) levels = next;
			},
			onResolution(info) {
				if (!stopped) resolution = info;
			},
			onFatalError() {
				if (!stopped) playError = t('discover.vietnam.streamError');
			}
		})
			.then((h) => {
				if (stopped) {
					h.destroy();
					return;
				}
				handle = h;
				hlsHandle = h;
				void el.play().catch(() => {});
			})
			.catch(() => {
				if (!stopped) playError = t('discover.vietnam.streamError');
			});

		return () => {
			report(true);
			stopped = true;
			el.removeEventListener('error', onErr);
			el.removeEventListener('timeupdate', onTime);
			el.removeEventListener('pause', onPause);
			el.removeEventListener('ended', onEnded);
			handle?.destroy();
			hlsHandle = null;
		};
	});

	function pickLevel(nextIdx: number) {
		selectedLevel = nextIdx;
		hlsHandle?.setLevel(nextIdx);
	}
</script>

<div class="vn-cinema">
	<div class="vn-stage">
		<!-- svelte-ignore a11y_media_has_caption -->
		<video
			bind:this={video}
			class="vn-video"
			poster={poster ? vietnamAssetUrl(poster) : undefined}
			controls
			playsinline
			autoplay
			preload="auto"
		></video>

		{#if loading && !effectiveError}
			<div class="vn-overlay" aria-live="polite">
				<span class="vn-spinner" aria-hidden="true"></span>
				<span>{t('discover.vietnam.preparing')}</span>
			</div>
		{/if}

		{#if effectiveError}
			<div class="vn-overlay vn-overlay-err" role="alert">
				<div class="vn-err-row">
					<Icon name="alert" size={20} />
					<span>{effectiveError}</span>
				</div>
				{#if onretry}
					<Button size="sm" variant="primary" onclick={onretry}>{t('discover.vietnam.retry')}</Button>
				{/if}
			</div>
		{/if}
	</div>

	<div class="vn-bar">
		<div class="vn-bar-left">
			{#if session?.episode}
				<span class="vn-pill-badge">{session.episode}</span>
			{/if}
			{#if resolution}
				<span class="vn-res-badge" class:is-4k={resolution.is4K}>
					{resolution.label}
				</span>
			{/if}
			{#if levels.length > 0}
				<label class="vn-quality">
					<span class="vn-quality-label">{t('discover.vietnam.qualityLabel')}</span>
					<select
						class="vn-quality-select"
						aria-label={t('discover.vietnam.qualityLabel')}
						value={selectedLevel}
						onchange={(e) => pickLevel(Number((e.currentTarget as HTMLSelectElement).value))}
					>
						<option value={-1}>
							{t('discover.vietnam.qualityAuto')}{resolution?.tier ? ` (${resolution.tier})` : ''}
						</option>
						{#each levels as lvl (lvl.index)}
							<option value={lvl.index}>{lvl.label}</option>
						{/each}
					</select>
				</label>
			{/if}
		</div>

		{#if hasPrev || hasNext}
			<div class="vn-bar-nav">
				<Button size="sm" icon="chevronLeft" disabled={!hasPrev || switching} onclick={() => onprev?.()}>
					{t('discover.vietnam.prevEp')}
				</Button>
				<Button size="sm" icon="chevronRight" disabled={!hasNext || switching} onclick={() => onnext?.()}>
					{t('discover.vietnam.nextEp')}
				</Button>
			</div>
		{/if}
	</div>
</div>

<style>
	.vn-cinema {
		display: flex;
		flex-direction: column;
		border-radius: 16px;
		border: 1px solid var(--line-strong);
		background: var(--surface-1);
		overflow: hidden;
		box-shadow: var(--shadow-card);
	}
	.vn-stage {
		position: relative;
		width: 100%;
		aspect-ratio: 16 / 9;
		max-height: 74dvh;
		background: #000;
		display: grid;
		place-items: center;
	}
	.vn-video {
		width: 100%;
		height: 100%;
		max-height: 74dvh;
		background: #000;
		display: block;
	}
	.vn-overlay {
		position: absolute;
		inset: 0;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 12px;
		padding: 20px;
		background: rgb(10 10 14 / 0.72);
		color: #fff;
		font-size: var(--text-sm);
		text-align: center;
	}
	.vn-overlay-err {
		background: rgb(14 14 18 / 0.88);
	}
	.vn-err-row {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		max-width: 480px;
	}
	.vn-spinner {
		width: 28px;
		height: 28px;
		border-radius: 999px;
		border: 3px solid rgb(255 255 255 / 0.25);
		border-top-color: #fff;
		animation: vn-spin 0.8s linear infinite;
	}
	@keyframes vn-spin {
		to {
			transform: rotate(360deg);
		}
	}
	.vn-bar {
		display: flex;
		align-items: center;
		justify-content: space-between;
		flex-wrap: wrap;
		gap: 10px;
		padding: 12px 16px;
		border-top: 1px solid var(--line);
		background: var(--surface-1);
	}
	.vn-bar-left {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 8px;
		min-width: 0;
	}
	.vn-pill-badge,
	.vn-res-badge {
		display: inline-flex;
		align-items: center;
		min-height: 30px;
		padding: 0 10px;
		border-radius: 999px;
		border: 1px solid var(--line);
		background: var(--surface-2);
		color: var(--text-muted);
		font-size: var(--text-xs);
		font-weight: 600;
		white-space: nowrap;
	}
	.vn-res-badge {
		color: var(--text);
	}
	.vn-res-badge.is-4k {
		background: color-mix(in srgb, var(--accent-fill) 20%, transparent);
		border-color: color-mix(in srgb, var(--accent-fill) 55%, transparent);
		color: var(--accent-text);
		font-weight: 700;
	}
	.vn-quality {
		display: inline-flex;
		align-items: center;
		gap: 6px;
	}
	.vn-quality-label {
		font-size: var(--text-xs);
		color: var(--text-muted);
		font-weight: 600;
	}
	.vn-quality-select {
		min-height: 36px;
		padding: 0 10px;
		border-radius: 10px;
		border: 1px solid var(--line-strong);
		background: var(--surface-2);
		color: var(--text);
		font: 500 var(--text-xs)/1.2 var(--font-ui);
		cursor: pointer;
	}
	.vn-bar-nav {
		display: flex;
		align-items: center;
		gap: 8px;
	}
	@media (max-width: 639px) {
		.vn-cinema {
			border-radius: 12px;
		}
		.vn-bar {
			padding: 10px 12px;
		}
		.vn-quality-select {
			min-height: 44px;
			font-size: var(--text-sm);
		}
		.vn-bar-nav {
			width: 100%;
		}
		.vn-bar-nav :global(button) {
			flex: 1;
			min-height: 44px;
		}
	}
</style>

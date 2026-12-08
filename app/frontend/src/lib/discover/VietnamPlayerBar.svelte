<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { formatVietnamTime } from './vietnam.ts';
	import type { VietnamQualityLevel, VietnamResolutionInfo } from './vietnam-hls.ts';

	const SPEEDS = [0.5, 0.75, 1, 1.25, 1.5, 1.75, 2];

	let {
		paused = true,
		currentTime = 0,
		duration = 0,
		bufferedEnd = 0,
		volume = 1,
		muted = false,
		playbackRate = 1,
		fillMode = false,
		fullscreen = false,
		pipSupported = false,
		levels = [],
		selectedLevel = -1,
		resolution = null,
		hasPrev = false,
		hasNext = false,
		switching = false,
		activeMenu = $bindable<'none' | 'speed' | 'quality'>('none'),
		ontoggleplay,
		onseek,
		onscrubbing,
		onskip,
		onvolume,
		ontogglemute,
		onspeed,
		onlevel,
		ontogglefill,
		ontogglepip,
		ontogglefullscreen,
		onprev,
		onnext,
		oninteract
	}: {
		paused: boolean;
		currentTime: number;
		duration: number;
		bufferedEnd: number;
		volume: number;
		muted: boolean;
		playbackRate: number;
		fillMode: boolean;
		fullscreen: boolean;
		pipSupported: boolean;
		levels: VietnamQualityLevel[];
		selectedLevel: number;
		resolution: VietnamResolutionInfo | null;
		hasPrev: boolean;
		hasNext: boolean;
		switching: boolean;
		activeMenu: 'none' | 'speed' | 'quality';
		ontoggleplay: () => void;
		onseek: (sec: number) => void;
		onscrubbing: (active: boolean) => void;
		onskip: (delta: number) => void;
		onvolume: (val: number) => void;
		ontogglemute: () => void;
		onspeed: (rate: number) => void;
		onlevel: (idx: number) => void;
		ontogglefill: () => void;
		ontogglepip: () => void;
		ontogglefullscreen: () => void;
		onprev?: () => void;
		onnext?: () => void;
		oninteract: () => void;
	} = $props();

	let trackEl = $state<HTMLDivElement>();
	let scrubbing = $state(false);
	let scrubTime = $state(0);
	let hoverRatio = $state<number | null>(null);

	const shownTime = $derived(scrubbing ? scrubTime : currentTime);
	const playedPct = $derived(duration > 0 ? Math.min(100, Math.max(0, (shownTime / duration) * 100)) : 0);
	const bufferedPct = $derived(duration > 0 ? Math.min(100, Math.max(0, (bufferedEnd / duration) * 100)) : 0);
	const hoverTime = $derived(hoverRatio !== null && duration > 0 ? hoverRatio * duration : null);
	const qualityPill = $derived.by(() => {
		if (selectedLevel >= 0) {
			const match = levels.find((l) => l.index === selectedLevel);
			if (match) return match.height >= 2160 ? '4K' : match.height > 0 ? `${match.height}p` : match.label;
		}
		return resolution?.tier || t('discover.vietnam.qualityAuto');
	});

	function ratioFromEvent(e: PointerEvent): number {
		if (!trackEl) return 0;
		const rect = trackEl.getBoundingClientRect();
		if (rect.width <= 0) return 0;
		return Math.min(1, Math.max(0, (e.clientX - rect.left) / rect.width));
	}

	function startScrub(e: PointerEvent) {
		if (duration <= 0) return;
		e.stopPropagation();
		oninteract();
		activeMenu = 'none';
		scrubbing = true;
		onscrubbing(true);
		(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
		const r = ratioFromEvent(e);
		scrubTime = r * duration;
		onseek(scrubTime);
	}

	function moveScrub(e: PointerEvent) {
		const r = ratioFromEvent(e);
		hoverRatio = r;
		if (!scrubbing || duration <= 0) return;
		oninteract();
		scrubTime = r * duration;
		onseek(scrubTime);
	}

	function endScrub(e: PointerEvent) {
		if (!scrubbing) return;
		scrubbing = false;
		onscrubbing(false);
		try {
			(e.currentTarget as HTMLElement).releasePointerCapture(e.pointerId);
		} catch {
			// Ignore if pointer capture already ended.
		}
	}

	function toggleMenu(kind: 'speed' | 'quality') {
		oninteract();
		activeMenu = activeMenu === kind ? 'none' : kind;
	}
</script>

<!-- svelte-ignore a11y_click_events_have_key_events -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="vp-bar" onclick={(e) => e.stopPropagation()} onpointermove={oninteract}>
	<div
		bind:this={trackEl}
		class="vp-scrub"
		class:scrubbing
		role="slider"
		tabindex="0"
		aria-label={t('discover.vietnam.seekTimeline')}
		aria-valuemin={0}
		aria-valuemax={Math.floor(duration)}
		aria-valuenow={Math.floor(shownTime)}
		onpointerdown={startScrub}
		onpointermove={moveScrub}
		onpointerup={endScrub}
		onpointercancel={endScrub}
		onpointerleave={() => (hoverRatio = null)}
		onkeydown={(e) => {
			if (e.key === 'ArrowLeft') onskip(-5);
			else if (e.key === 'ArrowRight') onskip(5);
		}}
	>
		{#if hoverTime !== null && hoverRatio !== null}
			<div class="vp-tooltip" style={`left: ${Math.min(94, Math.max(6, hoverRatio * 100))}%`}>
				{formatVietnamTime(hoverTime)}
			</div>
		{/if}
		<div class="vp-track">
			<div class="vp-buf" style={`width: ${bufferedPct}%`}></div>
			<div class="vp-fill" style={`width: ${playedPct}%`}></div>
			<div class="vp-thumb" style={`left: ${playedPct}%`}></div>
		</div>
	</div>

	<div class="vp-row">
		<div class="vp-left">
			<button
				type="button"
				class="vp-btn"
				aria-label={paused ? t('discover.vietnam.play') : t('discover.vietnam.pause')}
				onclick={() => {
					oninteract();
					ontoggleplay();
				}}
			>
				{#if paused}
					<svg viewBox="0 0 24 24" width="20" height="20" fill="currentColor" aria-hidden="true">
						<path d="M8 5.14v13.72a1 1 0 0 0 1.53.85l11-6.86a1 1 0 0 0 0-1.7l-11-6.86A1 1 0 0 0 8 5.14z" />
					</svg>
				{:else}
					<svg viewBox="0 0 24 24" width="20" height="20" fill="currentColor" aria-hidden="true">
						<rect x="6" y="5" width="4" height="14" rx="1" />
						<rect x="14" y="5" width="4" height="14" rx="1" />
					</svg>
				{/if}
			</button>

			<button type="button" class="vp-btn vp-hide-xs" aria-label={t('discover.vietnam.rewind10')} onclick={() => onskip(-10)}>
				<svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
					<path d="M3 12a9 9 0 1 0 3-6.7L3 8" />
					<path d="M3 3v5h5" />
					<text x="12" y="15" text-anchor="middle" fill="currentColor" stroke="none" font-size="7.5" font-weight="700">10</text>
				</svg>
			</button>

			<button type="button" class="vp-btn vp-hide-xs" aria-label={t('discover.vietnam.forward10')} onclick={() => onskip(10)}>
				<svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
					<path d="M21 12a9 9 0 1 1-3-6.7L21 8" />
					<path d="M21 3v5h-5" />
					<text x="12" y="15" text-anchor="middle" fill="currentColor" stroke="none" font-size="7.5" font-weight="700">10</text>
				</svg>
			</button>

			<div class="vp-vol">
				<button type="button" class="vp-btn" aria-label={muted || volume === 0 ? t('discover.vietnam.unmute') : t('discover.vietnam.mute')} onclick={ontogglemute}>
					{#if muted || volume === 0}
						<svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
							<path d="M11 5L6 9H2v6h4l5 4V5z" />
							<line x1="23" y1="9" x2="17" y2="15" />
							<line x1="17" y1="9" x2="23" y2="15" />
						</svg>
					{:else}
						<svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
							<path d="M11 5L6 9H2v6h4l5 4V5z" />
							<path d="M15.54 8.46a5 5 0 0 1 0 7.07" />
							{#if volume > 0.5}
								<path d="M19.07 4.93a10 10 0 0 1 0 14.14" />
							{/if}
						</svg>
					{/if}
				</button>
				<input
					type="range"
					class="vp-vol-range"
					min="0"
					max="1"
					step="0.05"
					aria-label={t('discover.vietnam.volume')}
					value={muted ? 0 : volume}
					oninput={(e) => onvolume(Number((e.currentTarget as HTMLInputElement).value))}
				/>
			</div>

			<span class="vp-time">
				{formatVietnamTime(shownTime)} <span class="vp-time-dim">/ {formatVietnamTime(duration)}</span>
			</span>
		</div>

		<div class="vp-right">
			{#if hasPrev}
				<button type="button" class="vp-btn" disabled={switching} aria-label={t('discover.vietnam.prevEp')} title={t('discover.vietnam.prevEp')} onclick={() => onprev?.()}>
					<svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" aria-hidden="true">
						<rect x="4" y="5" width="2.5" height="14" rx="1" />
						<path d="M19 5.5v13L9 12l10-6.5z" />
					</svg>
				</button>
			{/if}
			{#if hasNext}
				<button type="button" class="vp-btn" disabled={switching} aria-label={t('discover.vietnam.nextEp')} title={t('discover.vietnam.nextEp')} onclick={() => onnext?.()}>
					<svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" aria-hidden="true">
						<path d="M5 5.5v13L15 12 5 5.5z" />
						<rect x="17.5" y="5" width="2.5" height="14" rx="1" />
					</svg>
				</button>
			{/if}

			<div class="vp-menu-wrap">
				<button type="button" class="vp-pill-btn" class:active={activeMenu === 'speed' || playbackRate !== 1} onclick={() => toggleMenu('speed')}>
					{playbackRate}x
				</button>
				{#if activeMenu === 'speed'}
					<div class="vp-popover" role="menu">
						<div class="vp-pop-title">{t('discover.vietnam.speedLabel')}</div>
						{#each SPEEDS as rate (rate)}
							<button
								type="button"
								class="vp-pop-item"
								class:selected={playbackRate === rate}
								onclick={() => {
									onspeed(rate);
									activeMenu = 'none';
								}}
							>
								<span>{rate === 1 ? t('discover.vietnam.speedNormal') : `${rate}x`}</span>
								{#if playbackRate === rate}<span>✓</span>{/if}
							</button>
						{/each}
					</div>
				{/if}
			</div>

			{#if levels.length > 0}
				<div class="vp-menu-wrap">
					<button
						type="button"
						class="vp-pill-btn"
						class:active={activeMenu === 'quality' || selectedLevel >= 0}
						class:is-4k={resolution?.is4K}
						onclick={() => toggleMenu('quality')}
					>
						{qualityPill}
					</button>
					{#if activeMenu === 'quality'}
						<div class="vp-popover" role="menu">
							<div class="vp-pop-title">{t('discover.vietnam.qualityLabel')}</div>
							<button
								type="button"
								class="vp-pop-item"
								class:selected={selectedLevel === -1}
								onclick={() => {
									onlevel(-1);
									activeMenu = 'none';
								}}
							>
								<span>{t('discover.vietnam.qualityAuto')}{resolution?.tier ? ` (${resolution.tier})` : ''}</span>
								{#if selectedLevel === -1}<span>✓</span>{/if}
							</button>
							{#each levels as lvl (lvl.index)}
								<button
									type="button"
									class="vp-pop-item"
									class:selected={selectedLevel === lvl.index}
									onclick={() => {
										onlevel(lvl.index);
										activeMenu = 'none';
									}}
								>
									<span>{lvl.label}</span>
									{#if selectedLevel === lvl.index}<span>✓</span>{/if}
								</button>
							{/each}
						</div>
					{/if}
				</div>
			{/if}

			<button type="button" class="vp-btn" class:active={fillMode} aria-label={fillMode ? t('discover.vietnam.fitScreen') : t('discover.vietnam.fillScreen')} title={fillMode ? t('discover.vietnam.fitScreen') : t('discover.vietnam.fillScreen')} onclick={ontogglefill}>
				<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
					<rect x="3" y="5" width="18" height="14" rx="2" />
					{#if fillMode}
						<path d="M8 9l-2 3 2 3M16 9l2 3-2 3" />
					{:else}
						<path d="M9 12h6M12 9v6" />
					{/if}
				</svg>
			</button>

			{#if pipSupported}
				<button type="button" class="vp-btn vp-hide-xs" aria-label={t('discover.vietnam.pip')} title={t('discover.vietnam.pip')} onclick={ontogglepip}>
					<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
						<rect x="3" y="5" width="18" height="14" rx="2" />
						<rect x="12" y="11" width="7" height="5" rx="1" fill="currentColor" />
					</svg>
				</button>
			{/if}

			<button type="button" class="vp-btn" aria-label={fullscreen ? t('discover.vietnam.exitFullscreen') : t('discover.vietnam.fullscreen')} title={fullscreen ? t('discover.vietnam.exitFullscreen') : t('discover.vietnam.fullscreen')} onclick={ontogglefullscreen}>
				{#if fullscreen}
					<svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
						<path d="M8 3v3a2 2 0 0 1-2 2H3m18 0h-3a2 2 0 0 1-2-2V3m0 18v-3a2 2 0 0 1 2-2h3M3 16h3a2 2 0 0 1 2 2v3" />
					</svg>
				{:else}
					<svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
						<path d="M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3" />
					</svg>
				{/if}
			</button>
		</div>
	</div>
</div>

<style>
	.vp-bar {
		position: absolute;
		inset: auto 0 0 0;
		z-index: 4;
		display: flex;
		flex-direction: column;
		gap: 6px;
		padding: 28px 14px 10px;
		background: linear-gradient(to top, rgb(0 0 0 / 0.88) 0%, rgb(0 0 0 / 0.52) 60%, transparent 100%);
		color: #fff;
		user-select: none;
	}
	.vp-scrub {
		position: relative;
		height: 24px;
		display: flex;
		align-items: center;
		cursor: pointer;
		touch-action: none;
	}
	.vp-track {
		position: relative;
		width: 100%;
		height: 4px;
		border-radius: 999px;
		background: rgb(255 255 255 / 0.24);
		transition: height 0.14s ease;
	}
	.vp-scrub:hover .vp-track,
	.vp-scrub.scrubbing .vp-track {
		height: 6px;
	}
	.vp-buf {
		position: absolute;
		inset: 0 auto 0 0;
		border-radius: 999px;
		background: rgb(255 255 255 / 0.34);
		pointer-events: none;
	}
	.vp-fill {
		position: absolute;
		inset: 0 auto 0 0;
		border-radius: 999px;
		background: var(--accent-fill, #e50914);
		pointer-events: none;
	}
	.vp-thumb {
		position: absolute;
		top: 50%;
		width: 14px;
		height: 14px;
		border-radius: 999px;
		background: #fff;
		box-shadow: 0 0 0 3px color-mix(in srgb, var(--accent-fill, #e50914) 55%, transparent);
		transform: translate(-50%, -50%) scale(0.85);
		transition: transform 0.14s ease;
		pointer-events: none;
	}
	.vp-scrub:hover .vp-thumb,
	.vp-scrub.scrubbing .vp-thumb {
		transform: translate(-50%, -50%) scale(1.15);
	}
	.vp-tooltip {
		position: absolute;
		bottom: 24px;
		transform: translateX(-50%);
		padding: 3px 8px;
		border-radius: 6px;
		background: rgb(14 14 18 / 0.92);
		border: 1px solid rgb(255 255 255 / 0.18);
		font-size: 11px;
		font-weight: 600;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
		pointer-events: none;
	}
	.vp-row {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
		min-width: 0;
	}
	.vp-left,
	.vp-right {
		display: flex;
		align-items: center;
		gap: 4px;
		min-width: 0;
	}
	.vp-btn,
	.vp-pill-btn {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		min-width: 36px;
		height: 36px;
		padding: 0 8px;
		border: 0;
		border-radius: 9px;
		background: transparent;
		color: #fff;
		font: 600 12px/1 var(--font-ui);
		cursor: pointer;
		transition: background 0.14s ease, color 0.14s ease;
	}
	.vp-btn:hover,
	.vp-pill-btn:hover {
		background: rgb(255 255 255 / 0.16);
	}
	.vp-btn:disabled {
		opacity: 0.4;
		cursor: not-allowed;
	}
	.vp-btn.active,
	.vp-pill-btn.active {
		background: rgb(255 255 255 / 0.22);
	}
	.vp-pill-btn {
		padding: 0 10px;
		border: 1px solid rgb(255 255 255 / 0.2);
		background: rgb(255 255 255 / 0.08);
	}
	.vp-pill-btn.is-4k {
		border-color: color-mix(in srgb, var(--accent-fill, #e50914) 80%, #fff);
		background: color-mix(in srgb, var(--accent-fill, #e50914) 35%, transparent);
	}
	.vp-vol {
		display: inline-flex;
		align-items: center;
		gap: 4px;
	}
	.vp-vol-range {
		width: 68px;
		accent-color: var(--accent-fill, #e50914);
		cursor: pointer;
	}
	.vp-time {
		margin-left: 4px;
		font-size: 12px;
		font-weight: 600;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
	}
	.vp-time-dim {
		color: rgb(255 255 255 / 0.65);
		font-weight: 500;
	}
	.vp-menu-wrap {
		position: relative;
	}
	.vp-popover {
		position: absolute;
		right: 0;
		bottom: calc(100% + 10px);
		min-width: 164px;
		max-height: 240px;
		overflow-y: auto;
		display: flex;
		flex-direction: column;
		gap: 2px;
		padding: 6px;
		border-radius: 12px;
		border: 1px solid rgb(255 255 255 / 0.16);
		background: rgb(16 16 20 / 0.96);
		backdrop-filter: blur(12px);
		box-shadow: 0 12px 32px rgb(0 0 0 / 0.6);
		z-index: 10;
	}
	.vp-pop-title {
		padding: 4px 8px 6px;
		font-size: 11px;
		font-weight: 700;
		text-transform: uppercase;
		letter-spacing: 0.05em;
		color: rgb(255 255 255 / 0.6);
	}
	.vp-pop-item {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 10px;
		min-height: 36px;
		padding: 0 10px;
		border: 0;
		border-radius: 8px;
		background: transparent;
		color: #fff;
		font: 500 13px/1.2 var(--font-ui);
		text-align: left;
		cursor: pointer;
		white-space: nowrap;
	}
	.vp-pop-item:hover {
		background: rgb(255 255 255 / 0.12);
	}
	.vp-pop-item.selected {
		background: color-mix(in srgb, var(--accent-fill, #e50914) 28%, transparent);
		font-weight: 700;
	}
	@media (max-width: 639px) {
		.vp-bar {
			padding: 20px 8px 8px;
		}
		.vp-vol-range,
		.vp-hide-xs {
			display: none;
		}
		.vp-btn,
		.vp-pill-btn {
			min-width: 40px;
			height: 40px;
		}
		.vp-pop-item {
			min-height: 42px;
		}
		.vp-time {
			font-size: 11px;
		}
	}
</style>

<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { vietnamAssetUrl, type VietnamStreamSession } from './vietnam.ts';
	import {
		attachVietnamHLS,
		type VietnamHLSHandle,
		type VietnamQualityLevel,
		type VietnamResolutionInfo
	} from './vietnam-hls.ts';
	import VietnamPlayerBar from './VietnamPlayerBar.svelte';
	import VietnamPlayerOverlays from './VietnamPlayerOverlays.svelte';

	const PREFS_KEY = 'holyarrs.vietnam.playerPrefs';
	const SPEEDS = [0.5, 0.75, 1, 1.25, 1.5, 1.75, 2];

	let {
		session,
		title = '',
		poster = '',
		startTime = 0,
		loading = false,
		streamError = '',
		hasPrev = false,
		hasNext = false,
		nextLabel = '',
		switching = false,
		savedAtTime = 0,
		onprev,
		onnext,
		onretry,
		onprogress
	}: {
		session: VietnamStreamSession | null;
		title?: string;
		poster?: string;
		startTime?: number;
		loading?: boolean;
		streamError?: string;
		hasPrev?: boolean;
		hasNext?: boolean;
		nextLabel?: string;
		switching?: boolean;
		savedAtTime?: number;
		onprev?: () => void;
		onnext?: () => void;
		onretry?: () => void;
		onprogress?: (time: number, duration: number, flush: boolean) => void;
	} = $props();

	let stageEl = $state<HTMLDivElement>();
	let video = $state<HTMLVideoElement>();
	let playError = $state('');
	let levels = $state<VietnamQualityLevel[]>([]);
	let selectedLevel = $state(-1);
	let resolution = $state<VietnamResolutionInfo | null>(null);
	let hlsHandle: VietnamHLSHandle | null = null;

	let paused = $state(true);
	let buffering = $state(false);
	let currentTime = $state(0);
	let duration = $state(0);
	let bufferedEnd = $state(0);
	let volume = $state(1);
	let muted = $state(false);
	let playbackRate = $state(1);
	let fillMode = $state(false);
	let fullscreen = $state(false);
	let pipSupported = $state(false);

	let hudVisible = $state(true);
	let scrubbing = $state(false);
	let activeMenu = $state<'none' | 'speed' | 'quality'>('none');
	let seekFlash = $state<{ side: 'left' | 'right'; delta: number; seq: number } | null>(null);
	let resumedBanner = $state(0);
	let nextCountdown = $state<number | null>(null);
	let nextDismissed = $state(false);

	let hudTimer: ReturnType<typeof setTimeout> | null = null;
	let flashTimer: ReturnType<typeof setTimeout> | null = null;
	let resumeTimer: ReturnType<typeof setTimeout> | null = null;
	let countdownTimer: ReturnType<typeof setInterval> | null = null;
	let tapTimer: ReturnType<typeof setTimeout> | null = null;
	let lastTap = { time: 0, side: 'center' as 'left' | 'right' | 'center' };
	let seekSeq = 0;

	const effectiveError = $derived(streamError || playError);
	const showHud = $derived(hudVisible || paused || scrubbing || activeMenu !== 'none' || !!effectiveError);
	const showUpNext = $derived(
		hasNext && !nextDismissed && (nextCountdown !== null || (duration > 90 && currentTime > 0 && duration - currentTime <= 12))
	);

	function loadPrefs() {
		try {
			const raw = localStorage.getItem(PREFS_KEY);
			if (!raw) return;
			const p = JSON.parse(raw);
			if (typeof p.volume === 'number' && p.volume >= 0 && p.volume <= 1) volume = p.volume;
			if (typeof p.muted === 'boolean') muted = p.muted;
			if (typeof p.rate === 'number' && p.rate >= 0.5 && p.rate <= 2) playbackRate = p.rate;
		} catch {
			// Ignore invalid stored preferences.
		}
	}

	function savePrefs() {
		try {
			localStorage.setItem(PREFS_KEY, JSON.stringify({ volume, muted, rate: playbackRate }));
		} catch {
			// Ignore storage refusal.
		}
	}

	function bumpHud() {
		hudVisible = true;
		if (hudTimer) clearTimeout(hudTimer);
		hudTimer = setTimeout(() => {
			if (!paused && !scrubbing && activeMenu === 'none') {
				hudVisible = false;
			}
		}, 2800);
	}

	function clearCountdown() {
		if (countdownTimer) {
			clearInterval(countdownTimer);
			countdownTimer = null;
		}
		nextCountdown = null;
	}

	function startAutoNextCountdown() {
		if (!hasNext || nextDismissed) return;
		clearCountdown();
		nextCountdown = 6;
		countdownTimer = setInterval(() => {
			if (nextCountdown === null) return;
			if (nextCountdown <= 1) {
				clearCountdown();
				onnext?.();
			} else {
				nextCountdown -= 1;
			}
		}, 1000);
	}

	function togglePlay() {
		if (!video) return;
		bumpHud();
		if (video.paused) {
			clearCountdown();
			void video.play().catch(() => {});
		} else {
			video.pause();
		}
	}

	function seekTo(sec: number) {
		if (!video || !Number.isFinite(sec)) return;
		const max = duration > 0 ? duration : Math.max(sec, 0);
		const target = Math.min(max, Math.max(0, sec));
		video.currentTime = target;
		currentTime = target;
		clearCountdown();
		if (duration > 0 && duration - target > 15) nextDismissed = false;
	}

	function skipBy(delta: number) {
		if (!video) return;
		seekTo((video.currentTime || currentTime) + delta);
		bumpHud();
		seekSeq++;
		seekFlash = { side: delta < 0 ? 'left' : 'right', delta, seq: seekSeq };
		if (flashTimer) clearTimeout(flashTimer);
		flashTimer = setTimeout(() => (seekFlash = null), 650);
	}

	function setVolume(val: number) {
		volume = Math.min(1, Math.max(0, val));
		muted = volume === 0;
		if (video) {
			video.volume = volume;
			video.muted = muted;
		}
		savePrefs();
		bumpHud();
	}

	function toggleMute() {
		muted = !muted;
		if (!muted && volume === 0) volume = 0.7;
		if (video) {
			video.volume = volume;
			video.muted = muted;
		}
		savePrefs();
		bumpHud();
	}

	function setSpeed(rate: number) {
		playbackRate = rate;
		if (video) video.playbackRate = rate;
		savePrefs();
		bumpHud();
	}

	function pickLevel(idx: number) {
		selectedLevel = idx;
		hlsHandle?.setLevel(idx);
		bumpHud();
	}

	async function toggleFullscreen() {
		bumpHud();
		if (document.fullscreenElement) {
			await document.exitFullscreen().catch(() => {});
			return;
		}
		if (stageEl?.requestFullscreen) {
			await stageEl.requestFullscreen().catch(() => {});
			return;
		}
		const webkitVideo = video as HTMLVideoElement & { webkitEnterFullscreen?: () => void };
		webkitVideo?.webkitEnterFullscreen?.();
	}

	async function togglePip() {
		if (!video || !document.pictureInPictureEnabled) return;
		bumpHud();
		if (document.pictureInPictureElement) {
			await document.exitPictureInPicture().catch(() => {});
		} else {
			await video.requestPictureInPicture().catch(() => {});
		}
	}

	function handleStagePointer(e: PointerEvent) {
		if (effectiveError || loading) return;
		if (activeMenu !== 'none') {
			activeMenu = 'none';
			bumpHud();
			return;
		}
		if (e.pointerType === 'mouse') {
			if (e.button !== 0) return;
			togglePlay();
			return;
		}
		const rect = stageEl?.getBoundingClientRect();
		const xRatio = rect && rect.width > 0 ? (e.clientX - rect.left) / rect.width : 0.5;
		const side: 'left' | 'right' | 'center' = xRatio < 0.35 ? 'left' : xRatio > 0.65 ? 'right' : 'center';
		const now = Date.now();
		if (side !== 'center' && lastTap.side === side && now - lastTap.time < 300) {
			if (tapTimer) clearTimeout(tapTimer);
			lastTap = { time: 0, side: 'center' };
			skipBy(side === 'left' ? -10 : 10);
			return;
		}
		lastTap = { time: now, side };
		if (tapTimer) clearTimeout(tapTimer);
		tapTimer = setTimeout(() => {
			if (hudVisible && !paused) {
				hudVisible = false;
			} else {
				bumpHud();
			}
		}, 230);
	}

	function handleKeydown(e: KeyboardEvent) {
		const target = e.target as HTMLElement | null;
		if (target && /^(INPUT|TEXTAREA|SELECT|BUTTON|A)$/.test(target.tagName)) return;
		if (!session || !video) return;
		switch (e.key) {
			case ' ':
			case 'k':
			case 'K':
				e.preventDefault();
				togglePlay();
				break;
			case 'ArrowLeft':
				e.preventDefault();
				skipBy(-5);
				break;
			case 'ArrowRight':
				e.preventDefault();
				skipBy(5);
				break;
			case 'j':
			case 'J':
				e.preventDefault();
				skipBy(-10);
				break;
			case 'l':
			case 'L':
				e.preventDefault();
				skipBy(10);
				break;
			case 'ArrowUp':
				e.preventDefault();
				setVolume(volume + 0.1);
				break;
			case 'ArrowDown':
				e.preventDefault();
				setVolume(volume - 0.1);
				break;
			case 'm':
			case 'M':
				e.preventDefault();
				toggleMute();
				break;
			case 'f':
			case 'F':
				e.preventDefault();
				void toggleFullscreen();
				break;
			case 'p':
			case 'P':
				if (pipSupported) {
					e.preventDefault();
					void togglePip();
				}
				break;
			case 'n':
			case 'N':
				if (hasNext) {
					e.preventDefault();
					onnext?.();
				}
				break;
			case '[': {
				const idx = SPEEDS.indexOf(playbackRate);
				if (idx > 0) setSpeed(SPEEDS[idx - 1]);
				break;
			}
			case ']': {
				const idx = SPEEDS.indexOf(playbackRate);
				if (idx >= 0 && idx < SPEEDS.length - 1) setSpeed(SPEEDS[idx + 1]);
				break;
			}
		}
	}

	$effect(() => {
		const cur = session;
		const el = video;
		const resumeAt = untrack(() => (startTime > 5 ? Math.floor(startTime) : 0));
		playError = '';
		levels = [];
		selectedLevel = -1;
		resolution = null;
		hlsHandle = null;
		currentTime = resumeAt;
		duration = 0;
		bufferedEnd = 0;
		buffering = !!cur;
		paused = true;
		nextDismissed = false;
		clearCountdown();
		resumedBanner = resumeAt;
		if (resumeTimer) clearTimeout(resumeTimer);
		if (resumeAt > 0) {
			resumeTimer = setTimeout(() => (resumedBanner = 0), 5000);
		}
		if (!cur || !el) return;

		untrack(() => {
			el.volume = volume;
			el.muted = muted;
			el.playbackRate = playbackRate;
		});

		let stopped = false;
		let handle: VietnamHLSHandle | null = null;
		let lastSaved = 0;
		const url = vietnamAssetUrl(cur.manifest_url);

		const report = (force = false) => {
			if (!onprogress || !el) return;
			const now = Date.now();
			if (!force && now - lastSaved < 4000) return;
			if (Number.isFinite(el.currentTime) && el.currentTime > 1) {
				lastSaved = now;
				onprogress(el.currentTime, Number.isFinite(el.duration) ? el.duration : 0, force);
			}
		};

		const syncBuffer = () => {
			if (!el.buffered || el.buffered.length === 0) return;
			bufferedEnd = el.buffered.end(el.buffered.length - 1);
		};

		const onPlay = () => {
			paused = false;
			bumpHud();
		};
		const onPause = () => {
			paused = true;
			hudVisible = true;
			report(true);
		};
		const onWaiting = () => (buffering = true);
		const onPlaying = () => {
			buffering = false;
			paused = false;
		};
		const onCanPlay = () => (buffering = false);
		const onLoadedMeta = () => {
			if (Number.isFinite(el.duration) && el.duration > 0) duration = el.duration;
			el.playbackRate = playbackRate;
		};
		const onDuration = () => {
			if (Number.isFinite(el.duration) && el.duration > 0) duration = el.duration;
		};
		const onTime = () => {
			if (!scrubbing) currentTime = el.currentTime;
			syncBuffer();
			report(false);
		};
		const onSeeked = () => {
			currentTime = el.currentTime;
			report(true);
		};
		const onEnded = () => {
			paused = true;
			hudVisible = true;
			report(true);
			startAutoNextCountdown();
		};
		const onErr = () => {
			if (!stopped) {
				buffering = false;
				playError = t('discover.vietnam.streamError');
			}
		};
		const onVis = () => {
			if (document.visibilityState === 'hidden') report(true);
		};
		const onHide = () => report(true);

		el.addEventListener('play', onPlay);
		el.addEventListener('pause', onPause);
		el.addEventListener('waiting', onWaiting);
		el.addEventListener('playing', onPlaying);
		el.addEventListener('canplay', onCanPlay);
		el.addEventListener('loadedmetadata', onLoadedMeta);
		el.addEventListener('durationchange', onDuration);
		el.addEventListener('progress', syncBuffer);
		el.addEventListener('timeupdate', onTime);
		el.addEventListener('seeked', onSeeked);
		el.addEventListener('ended', onEnded);
		el.addEventListener('error', onErr);
		document.addEventListener('visibilitychange', onVis);
		window.addEventListener('pagehide', onHide);

		void attachVietnamHLS(el, url, {
			startTime: resumeAt,
			onLevels(next) {
				if (!stopped) levels = next;
			},
			onResolution(info) {
				if (!stopped) resolution = info;
			},
			onFatalError() {
				if (!stopped) {
					buffering = false;
					playError = t('discover.vietnam.streamError');
				}
			}
		})
			.then((h) => {
				if (stopped) {
					h.destroy();
					return;
				}
				handle = h;
				hlsHandle = h;
				void el.play().catch(() => {
					buffering = false;
				});
			})
			.catch(() => {
				if (!stopped) {
					buffering = false;
					playError = t('discover.vietnam.streamError');
				}
			});

		return () => {
			report(true);
			stopped = true;
			clearCountdown();
			el.removeEventListener('play', onPlay);
			el.removeEventListener('pause', onPause);
			el.removeEventListener('waiting', onWaiting);
			el.removeEventListener('playing', onPlaying);
			el.removeEventListener('canplay', onCanPlay);
			el.removeEventListener('loadedmetadata', onLoadedMeta);
			el.removeEventListener('durationchange', onDuration);
			el.removeEventListener('progress', syncBuffer);
			el.removeEventListener('timeupdate', onTime);
			el.removeEventListener('seeked', onSeeked);
			el.removeEventListener('ended', onEnded);
			el.removeEventListener('error', onErr);
			document.removeEventListener('visibilitychange', onVis);
			window.removeEventListener('pagehide', onHide);
			handle?.destroy();
			hlsHandle = null;
		};
	});

	onMount(() => {
		loadPrefs();
		pipSupported = typeof document !== 'undefined' && !!document.pictureInPictureEnabled;
		const onFs = () => (fullscreen = !!document.fullscreenElement);
		document.addEventListener('fullscreenchange', onFs);
		window.addEventListener('keydown', handleKeydown);
		return () => {
			document.removeEventListener('fullscreenchange', onFs);
			window.removeEventListener('keydown', handleKeydown);
			if (hudTimer) clearTimeout(hudTimer);
			if (flashTimer) clearTimeout(flashTimer);
			if (resumeTimer) clearTimeout(resumeTimer);
			if (tapTimer) clearTimeout(tapTimer);
			clearCountdown();
		};
	});
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
	bind:this={stageEl}
	class="vp-shell"
	class:hud-hidden={!showHud}
	class:fullscreen
	onpointermove={bumpHud}
	onmouseleave={() => {
		if (!paused && !scrubbing && activeMenu === 'none') hudVisible = false;
	}}
	ondblclick={(e) => {
		if ((e.target as HTMLElement)?.closest('.vp-bar, .vp-center-controls, .vp-upnext, .vp-resume-pill')) return;
		void toggleFullscreen();
	}}
>
	<!-- svelte-ignore a11y_media_has_caption -->
	<video
		bind:this={video}
		class="vp-video"
		class:fill={fillMode}
		poster={poster ? vietnamAssetUrl(poster) : undefined}
		playsinline
		preload="auto"
		onpointerup={handleStagePointer}
	></video>

	<VietnamPlayerOverlays
		{session}
		{title}
		{paused}
		{loading}
		{buffering}
		{effectiveError}
		{savedAtTime}
		{resolution}
		{seekFlash}
		{resumedBanner}
		{showUpNext}
		{nextCountdown}
		{nextLabel}
		ontoggleplay={togglePlay}
		onskip={skipBy}
		onstartover={() => {
			resumedBanner = 0;
			seekTo(0);
		}}
		{onretry}
		onplaynext={() => {
			clearCountdown();
			onnext?.();
		}}
		oncancelnext={() => {
			clearCountdown();
			nextDismissed = true;
		}}
	/>

	{#if session && !effectiveError}
		<VietnamPlayerBar
			{paused}
			{currentTime}
			{duration}
			{bufferedEnd}
			{volume}
			{muted}
			{playbackRate}
			{fillMode}
			{fullscreen}
			{pipSupported}
			{levels}
			{selectedLevel}
			{resolution}
			{hasPrev}
			{hasNext}
			{switching}
			bind:activeMenu
			ontoggleplay={togglePlay}
			onseek={seekTo}
			onscrubbing={(v) => {
				scrubbing = v;
				bumpHud();
			}}
			onskip={skipBy}
			onvolume={setVolume}
			ontogglemute={toggleMute}
			onspeed={setSpeed}
			onlevel={pickLevel}
			ontogglefill={() => {
				fillMode = !fillMode;
				bumpHud();
			}}
			ontogglepip={() => void togglePip()}
			ontogglefullscreen={() => void toggleFullscreen()}
			{onprev}
			{onnext}
			oninteract={bumpHud}
		/>
	{/if}
</div>

<style>
	.vp-shell {
		position: relative;
		width: 100%;
		aspect-ratio: 16 / 9;
		max-height: 78dvh;
		border-radius: 16px;
		border: 1px solid var(--line-strong);
		background: #050507;
		overflow: hidden;
		box-shadow: var(--shadow-card);
		user-select: none;
		-webkit-tap-highlight-color: transparent;
	}
	.vp-shell.fullscreen {
		max-height: 100dvh;
		border-radius: 0;
		border: 0;
	}
	.vp-shell.hud-hidden {
		cursor: none;
	}
	.vp-video {
		width: 100%;
		height: 100%;
		object-fit: contain;
		background: #000;
		display: block;
	}
	.vp-video.fill {
		object-fit: cover;
	}
	.vp-shell.hud-hidden :global(.vp-top-hud),
	.vp-shell.hud-hidden :global(.vp-center-controls),
	.vp-shell.hud-hidden :global(.vp-bar) {
		opacity: 0;
		pointer-events: none;
	}
	@media (max-width: 639px) {
		.vp-shell {
			border-radius: 12px;
		}
	}
</style>

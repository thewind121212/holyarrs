// Dedicated 4K-capable HLS loader for the Vietnam watch page.
// Unlike the trailer helper, this keeps HEVC/AV1/2160p levels uncapped and lets the viewer pick a quality level.
import type HlsType from 'hls.js';
import { to } from '#lib/core/paths.ts';

const HLS_SCRIPT = '/vendor/hls-1.7.3.min.js';

// hls.js injects <track src="data:,WEBVTT"> for native captions which the strict media-src CSP blocks.
const NO_TRACKS = {
	renderTextTracksNatively: false,
	enableID3MetadataCues: false,
	enableEmsgMetadataCues: false,
	enableDateRangeMetadataCues: false
} as const;

export interface VietnamQualityLevel {
	index: number;
	width: number;
	height: number;
	bitrate: number;
	label: string;
}

export interface VietnamResolutionInfo {
	width: number;
	height: number;
	tier: string;
	label: string;
	is4K: boolean;
	levelIndex: number;
}

export interface VietnamHLSHandle {
	setLevel: (index: number) => void;
	destroy: () => void;
}

export interface VietnamHLSOptions {
	startTime?: number;
	onLevels?: (levels: VietnamQualityLevel[]) => void;
	onResolution?: (info: VietnamResolutionInfo) => void;
	onFatalError?: (detail: string) => void;
}

export function vietnamResTier(width: number, height: number): string {
	if (height >= 2160 || width >= 3840) return '4K';
	if (height >= 1440 || width >= 2560) return '2K';
	if (height >= 1080 || width >= 1920) return '1080p';
	if (height >= 720 || width >= 1280) return '720p';
	if (height >= 480) return '480p';
	if (height > 0) return `${height}p`;
	return '';
}

export function formatVietnamResolution(width: number, height: number, levelIndex = -1): VietnamResolutionInfo | null {
	if (!width && !height) return null;
	const tier = vietnamResTier(width, height);
	const dims = width > 0 && height > 0 ? `${width}×${height}` : tier;
	const label = tier && dims !== tier ? `${tier} · ${dims}` : dims;
	return {
		width,
		height,
		tier,
		label,
		is4K: height >= 2160 || width >= 3840,
		levelIndex
	};
}

function formatLevelLabel(width: number, height: number, bitrate: number, index: number): string {
	const tier = vietnamResTier(width, height);
	const mbps = bitrate > 0 ? `${(bitrate / 1_000_000).toFixed(1)} Mbps` : '';
	if (tier && height >= 2160) return mbps ? `4K (2160p) · ${mbps}` : '4K (2160p)';
	if (tier) return mbps ? `${tier} · ${mbps}` : tier;
	if (mbps) return mbps;
	return `#${index + 1}`;
}

let loading: Promise<typeof HlsType> | null = null;
function loadHls(): Promise<typeof HlsType> {
	loading ??= (import(/* @vite-ignore */ to(HLS_SCRIPT)) as Promise<{ default: typeof HlsType }>).then((m) => m.default);
	loading.catch(() => (loading = null));
	return loading;
}

export async function attachVietnamHLS(video: HTMLVideoElement, url: string, opts: VietnamHLSOptions = {}): Promise<VietnamHLSHandle> {
	const start = opts.startTime && opts.startTime > 5 ? Math.floor(opts.startTime) : 0;
	let currentLevel = -1;

	const reportVideoDims = () => {
		const info = formatVietnamResolution(video.videoWidth, video.videoHeight, currentLevel);
		if (info) opts.onResolution?.(info);
	};

	video.addEventListener('loadedmetadata', reportVideoDims);
	video.addEventListener('resize', reportVideoDims);

	const detachListeners = () => {
		video.removeEventListener('loadedmetadata', reportVideoDims);
		video.removeEventListener('resize', reportVideoDims);
	};

	let Hls: typeof HlsType | null = null;
	try {
		Hls = await loadHls();
	} catch {
		Hls = null;
	}

	if (Hls && Hls.isSupported()) {
		const hls = new Hls({
			startPosition: start > 0 ? start : -1,
			capLevelToPlayerSize: false,
			abrEwmaDefaultEstimate: 25_000_000,
			maxBufferLength: 30,
			maxMaxBufferLength: 60,
			backBufferLength: 30,
			enableWorker: true,
			...NO_TRACKS
		});
		hls.autoLevelCapping = -1;

		hls.on(Hls.Events.MANIFEST_PARSED, () => {
			const mapped: VietnamQualityLevel[] = hls.levels
				.map((l, index) => ({
					index,
					width: l.width || 0,
					height: l.height || 0,
					bitrate: l.bitrate || 0,
					label: formatLevelLabel(l.width || 0, l.height || 0, l.bitrate || 0, index)
				}))
				.sort((a, b) => b.height - a.height || b.bitrate - a.bitrate);

			opts.onLevels?.(mapped);
			if (mapped.length > 0) {
				// Start on the top variant while keeping ABR automatic so slow links can still step down.
				hls.startLevel = mapped[0].index;
			}
		});

		hls.on(Hls.Events.LEVEL_SWITCHED, (_e, data) => {
			currentLevel = data.level;
			const lvl = hls.levels[data.level];
			const w = video.videoWidth || lvl?.width || 0;
			const h = video.videoHeight || lvl?.height || 0;
			const info = formatVietnamResolution(w, h, data.level);
			if (info) opts.onResolution?.(info);
		});

		let netRetries = 0;
		hls.on(Hls.Events.ERROR, (_e, data) => {
			if (!data.fatal) return;
			if (data.type === Hls.ErrorTypes.MEDIA_ERROR) {
				hls.recoverMediaError();
				return;
			}
			if (data.type === Hls.ErrorTypes.NETWORK_ERROR && netRetries < 2) {
				netRetries++;
				hls.startLoad();
				return;
			}
			opts.onFatalError?.(`${data.type}/${data.details}`);
		});

		hls.loadSource(url);
		hls.attachMedia(video);

		return {
			setLevel(index: number) {
				hls.nextLevel = index;
				if (index >= 0) hls.currentLevel = index;
			},
			destroy() {
				detachListeners();
				hls.destroy();
			}
		};
	}

	if (video.canPlayType('application/vnd.apple.mpegurl')) {
		if (start > 0) {
			video.addEventListener(
				'loadedmetadata',
				() => {
					video.currentTime = start;
				},
				{ once: true }
			);
		}
		video.src = url;
		opts.onLevels?.([]);
		return {
			setLevel() {},
			destroy() {
				detachListeners();
				video.removeAttribute('src');
				video.load();
			}
		};
	}

	detachListeners();
	throw new Error('HLS playback is not supported in this browser');
}

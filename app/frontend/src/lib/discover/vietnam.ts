import { api } from '#lib/core/api.ts';
import { to } from '#lib/core/paths.ts';
import type { ExploreCard } from '#lib/ui/title-cards.ts';

export type VietnamSource = 'auto' | 'kkphim' | 'nguonc' | 'vsmov';
export type VietnamCategory = 'movies' | 'shows' | 'classics' | 'all' | 'latest';

export interface VietnamItem {
	slug: string;
	source: string;
	name: string;
	origin_name: string;
	kind: 'movie' | 'show' | string;
	tmdb_id?: string;
	year?: number;
	quality?: string;
	language?: string;
	episode_current?: string;
	duration?: string;
	poster?: string;
	backdrop?: string;
	rating?: number;
}

export interface VietnamCatalog {
	source: string;
	category: string;
	query?: string;
	page: number;
	total_pages: number;
	total_items: number;
	items: VietnamItem[];
}

export interface VietnamEpisode {
	name: string;
	slug: string;
	has_stream: boolean;
}

export interface VietnamServer {
	name: string;
	episodes: VietnamEpisode[];
}

export interface VietnamExternalLink {
	label: string;
	url: string;
}

export interface VietnamDetail extends VietnamItem {
	description?: string;
	status?: string;
	genres?: string[];
	countries?: string[];
	actors?: string[];
	directors?: string[];
	servers: VietnamServer[];
	external_links?: VietnamExternalLink[];
}

export interface VietnamStreamSession {
	id: string;
	title: string;
	episode: string;
	manifest_url: string;
}

export interface VietnamHistoryItem {
	source: string;
	slug: string;
	name: string;
	kind: string;
	tmdb_id?: string;
	year?: number;
	poster?: string;
	serverIdx: number;
	episodeIdx: number;
	episodeName: string;
	time: number;
	duration: number;
	updatedAt: number;
}

const HISTORY_KEY = 'holyarrs.vietnam.history';
const HISTORY_MAX = 16;

export function vietnamAssetUrl(path?: string): string {
	if (!path) return '';
	return to(path);
}

export function vietnamToExploreCard(item: Pick<VietnamItem, 'tmdb_id' | 'kind' | 'name' | 'year' | 'poster'>): ExploreCard | null {
	if (!item.tmdb_id) return null;
	const kind = item.kind === 'show' ? 'show' : 'movie';
	return {
		key: `${kind}:tmdb:${item.tmdb_id}`,
		kind,
		name: item.name,
		year: item.year,
		image: item.poster ? vietnamAssetUrl(item.poster) : null,
		ref: `tmdb:${item.tmdb_id}`,
		badges: []
	};
}

export function vietnamWatchHref(params: { source?: string; slug: string; server?: number; ep?: number }): string {
	const qs = new URLSearchParams();
	qs.set('source', params.source || 'kkphim');
	qs.set('slug', params.slug);
	if (params.server && params.server > 0) qs.set('server', String(params.server));
	if (params.ep && params.ep > 0) qs.set('ep', String(params.ep));
	return to(`/vietnam/watch?${qs.toString()}`);
}

export function vietnamTitleHref(item: Pick<VietnamItem, 'tmdb_id' | 'kind' | 'name' | 'origin_name'>): string {
	if (item.tmdb_id) {
		const kind = item.kind === 'show' ? 'show' : 'movie';
		return to(`/title/${kind}/${encodeURIComponent(item.tmdb_id)}`);
	}
	const q = (item.origin_name || item.name || '').trim();
	return to(q ? `/search?q=${encodeURIComponent(q)}` : '/search');
}

export function fetchVietnamCatalog(
	params: { source: VietnamSource; category: VietnamCategory; q?: string; year?: number; page?: number },
	signal?: AbortSignal
): Promise<VietnamCatalog> {
	const qs = new URLSearchParams();
	qs.set('source', params.source);
	qs.set('category', params.category);
	if (params.q?.trim()) qs.set('q', params.q.trim());
	if (params.year && params.year > 0) qs.set('year', String(params.year));
	qs.set('page', String(params.page && params.page > 0 ? params.page : 1));
	return api.get<VietnamCatalog>(`/vietnam/catalog?${qs.toString()}`, signal);
}

export function fetchVietnamDetail(source: string, slug: string, signal?: AbortSignal): Promise<VietnamDetail> {
	return api.get<VietnamDetail>(`/vietnam/title/${encodeURIComponent(source)}/${encodeURIComponent(slug)}`, signal);
}

export function startVietnamStream(body: { source: string; slug: string; server: number; episode: number }): Promise<VietnamStreamSession> {
	return api.post<VietnamStreamSession>('/vietnam/stream', body);
}

interface VietnamHistoryWire {
	source: string;
	slug: string;
	name: string;
	kind: string;
	tmdb_id?: string;
	year?: number;
	poster?: string;
	server_idx: number;
	episode_idx: number;
	episode_name: string;
	time: number;
	duration: number;
	updated_at: number;
}

function fromHistoryWire(w: VietnamHistoryWire): VietnamHistoryItem {
	return {
		source: w.source,
		slug: w.slug,
		name: w.name,
		kind: w.kind || 'movie',
		tmdb_id: w.tmdb_id || undefined,
		year: w.year || undefined,
		poster: w.poster || undefined,
		serverIdx: w.server_idx || 0,
		episodeIdx: w.episode_idx || 0,
		episodeName: w.episode_name || '',
		time: w.time || 0,
		duration: w.duration || 0,
		updatedAt: w.updated_at || 0
	};
}

function toHistoryWire(item: VietnamHistoryItem): VietnamHistoryWire {
	return {
		source: item.source,
		slug: item.slug,
		name: item.name,
		kind: item.kind || 'movie',
		tmdb_id: item.tmdb_id,
		year: item.year,
		poster: item.poster,
		server_idx: item.serverIdx,
		episode_idx: item.episodeIdx,
		episode_name: item.episodeName,
		time: item.time,
		duration: item.duration,
		updated_at: item.updatedAt
	};
}

export async function fetchVietnamHistory(
	filter?: { source: string; slug: string },
	signal?: AbortSignal
): Promise<VietnamHistoryItem[]> {
	const qs = new URLSearchParams();
	if (filter?.source && filter?.slug) {
		qs.set('source', filter.source);
		qs.set('slug', filter.slug);
	}
	const path = qs.toString() ? `/vietnam/history?${qs.toString()}` : '/vietnam/history';
	const res = await api.get<{ items?: VietnamHistoryWire[] }>(path, signal);
	const remote = (res.items ?? []).map(fromHistoryWire);
	if (filter?.source && filter?.slug) {
		return remote;
	}
	const local = readVietnamHistory();
	const byKey = new Map<string, VietnamHistoryItem>();
	for (const it of [...remote, ...local]) {
		const key = `${it.source}:${it.slug}`;
		const prev = byKey.get(key);
		if (!prev || it.updatedAt > prev.updatedAt) {
			byKey.set(key, it);
		}
	}
	const merged = Array.from(byKey.values())
		.sort((a, b) => (b.updatedAt || 0) - (a.updatedAt || 0))
		.slice(0, HISTORY_MAX);
	try {
		localStorage.setItem(HISTORY_KEY, JSON.stringify(merged));
	} catch {
		// Ignore private browsing storage refusals.
	}
	return merged;
}

export function syncVietnamHistory(item: VietnamHistoryItem, keepalive = false): VietnamHistoryItem[] {
	const next = saveVietnamHistory(item);
	const payload = JSON.stringify(toHistoryWire(item));
	if (keepalive && typeof fetch !== 'undefined') {
		void fetch(to('/api/v1/vietnam/history'), {
			method: 'PUT',
			credentials: 'same-origin',
			headers: { 'Content-Type': 'application/json' },
			body: payload,
			keepalive: true
		}).catch(() => {});
	} else {
		void api.put('/vietnam/history', toHistoryWire(item)).catch(() => {});
	}
	return next;
}

export function deleteVietnamHistoryRemote(source: string, slug: string): VietnamHistoryItem[] {
	const next = removeVietnamHistory(source, slug);
	void api.del(`/vietnam/history/${encodeURIComponent(source)}/${encodeURIComponent(slug)}`).catch(() => {});
	return next;
}

export function readVietnamHistory(): VietnamHistoryItem[] {
	try {
		const raw = localStorage.getItem(HISTORY_KEY);
		if (!raw) return [];
		const parsed = JSON.parse(raw);
		if (!Array.isArray(parsed)) return [];
		return parsed
			.filter((x): x is VietnamHistoryItem => !!x && typeof x.slug === 'string' && typeof x.name === 'string')
			.sort((a, b) => (b.updatedAt || 0) - (a.updatedAt || 0))
			.slice(0, HISTORY_MAX);
	} catch {
		return [];
	}
}

export function saveVietnamHistory(item: VietnamHistoryItem): VietnamHistoryItem[] {
	const list = readVietnamHistory().filter((x) => !(x.source === item.source && x.slug === item.slug));
	const next = [item, ...list].slice(0, HISTORY_MAX);
	try {
		localStorage.setItem(HISTORY_KEY, JSON.stringify(next));
	} catch {
		// Ignore private browsing storage refusals.
	}
	return next;
}

export function removeVietnamHistory(source: string, slug: string): VietnamHistoryItem[] {
	const next = readVietnamHistory().filter((x) => !(x.source === source && x.slug === slug));
	try {
		localStorage.setItem(HISTORY_KEY, JSON.stringify(next));
	} catch {
		// Ignore private browsing storage refusals.
	}
	return next;
}

export function formatVietnamTime(sec: number): string {
	if (!Number.isFinite(sec) || sec <= 0) return '0:00';
	const total = Math.floor(sec);
	const h = Math.floor(total / 3600);
	const m = Math.floor((total % 3600) / 60);
	const s = total % 60;
	if (h > 0) return `${h}:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
	return `${m}:${String(s).padStart(2, '0')}`;
}

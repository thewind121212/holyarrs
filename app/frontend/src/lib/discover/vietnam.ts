import { api } from '#lib/core/api.ts';
import { to } from '#lib/core/paths.ts';
import type { ExploreCard } from '#lib/ui/title-cards.ts';

export type VietnamSource = 'auto' | 'kkphim' | 'nguonc' | 'vsmov';
export type VietnamCategory = 'theater' | 'shows' | 'movies' | 'all' | 'latest';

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

export interface VietnamDetail extends VietnamItem {
	description?: string;
	status?: string;
	genres?: string[];
	countries?: string[];
	actors?: string[];
	directors?: string[];
	servers: VietnamServer[];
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

import { api } from '#lib/core/api.ts';
import { to } from '#lib/core/paths.ts';

export type VietnamSource = 'auto' | 'kkphim' | 'nguonc';
export type VietnamCategory = 'theater' | 'shows' | 'movies' | 'all' | 'latest';

export interface VietnamItem {
	slug: string;
	source: string;
	name: string;
	origin_name: string;
	kind: 'movie' | 'show' | string;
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
	download_url: string;
	filename: string;
}

export interface VietnamFolder {
	id: number;
	path: string;
	kind: string;
	label: string;
}

export interface VietnamDownload {
	id: string;
	source: string;
	slug: string;
	title: string;
	episode: string;
	folder_path: string;
	file_path?: string;
	status: 'queued' | 'downloading' | 'finished' | 'failed' | 'cancelled' | string;
	percent: number;
	segments_done: number;
	segments_total: number;
	bytes: number;
	error?: string;
	started_at: string;
	finished_at?: string;
}

export interface VietnamDownloadsAnswer {
	downloads: VietnamDownload[];
	folders: VietnamFolder[];
}

export function vietnamAssetUrl(path?: string): string {
	if (!path) return '';
	return to(path);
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

export function fetchVietnamDownloads(signal?: AbortSignal): Promise<VietnamDownloadsAnswer> {
	return api.get<VietnamDownloadsAnswer>('/vietnam/downloads', signal);
}

export function startVietnamDownload(body: {
	source: string;
	slug: string;
	server: number;
	episode: number;
	folder_id?: number;
}): Promise<VietnamDownload> {
	return api.post<VietnamDownload>('/vietnam/downloads', body);
}

export function deleteVietnamDownload(id: string): Promise<void> {
	return api.del(`/vietnam/downloads/${encodeURIComponent(id)}`);
}

export function formatVietnamBytes(bytes: number): string {
	if (!bytes || bytes <= 0) return '0 B';
	const units = ['B', 'KB', 'MB', 'GB', 'TB'];
	let idx = 0;
	let val = bytes;
	while (val >= 1024 && idx < units.length - 1) {
		val /= 1024;
		idx++;
	}
	return `${val >= 10 || idx === 0 ? Math.round(val) : val.toFixed(1)} ${units[idx]}`;
}

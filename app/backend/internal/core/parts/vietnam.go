package parts

func init() {
	for _, r := range []string{
		"GET /api/v1/vietnam/catalog",
		"GET /api/v1/vietnam/title/{source}/{slug}",
		"GET /api/v1/vietnam/image/{id}",
		"POST /api/v1/vietnam/stream",
		"GET /api/v1/vietnam/stream/{id}/manifest.m3u8",
		"GET /api/v1/vietnam/stream/{id}/seg/{n}",
		"GET /api/v1/vietnam/stream/{id}/download",
		"GET /api/v1/vietnam/downloads",
		"POST /api/v1/vietnam/downloads",
		"POST /api/v1/vietnam/downloads/batch",
		"DELETE /api/v1/vietnam/downloads/{id}",
	} {
		routeOwners[r] = Media
	}
	screenOwners["/vietnam"] = Media
}

package parts

func init() {
	for _, r := range []string{
		"GET /api/v1/vietnam/catalog",
		"GET /api/v1/vietnam/title/{source}/{slug}",
		"GET /api/v1/vietnam/image/{id}",
		"POST /api/v1/vietnam/stream",
		"GET /api/v1/vietnam/stream/{id}/manifest.m3u8",
		"GET /api/v1/vietnam/stream/{id}/seg/{n}",
		"GET /api/v1/vietnam/history",
		"PUT /api/v1/vietnam/history",
		"DELETE /api/v1/vietnam/history/{source}/{slug}",
	} {
		routeOwners[r] = Media
	}
	screenOwners["/vietnam"] = Media
	screenOwners["/vietnam/watch"] = Media
}

package discover

import (
	"context"
	"strings"
	"sync"
)

const vietnamSourceClassic = "classic"

type vnClassicSeed struct {
	slug        string
	name        string
	kind        string
	year        int
	description string
	posterURL   string
	remoteSrc   string // optional real upstream source where this slug exists outside page 1..4
	links       []VietnamExternalLink
}

// Curated classic Vietnamese titles from the 25-film classic list so vintage titles
// sitting outside page 1..4 of upstream catalogs or hosted on YouTube/VTVGo appear
// with posters and direct watch links inside the Phim co section.
var vnClassicSeeds = []vnClassicSeed{
	{
		slug:        "lang-vu-dai-ngay-ay",
		name:        "Làng Vũ Đại Ngày Ấy",
		kind:        "movie",
		year:        1982,
		description: "Tác phẩm kinh điển chuyển thể từ các truyện ngắn Chí Phèo, Lão Hạc và Sống mòn của nhà văn Nam Cao.",
		posterURL:   "https://i.ytimg.com/vi/TGRF5NMI_Zc/hqdefault.jpg",
		remoteSrc:   vietnamSourceNguonC,
		links: []VietnamExternalLink{
			{Label: "YouTube", URL: "https://www.youtube.com/watch?v=TGRF5NMI_Zc"},
		},
	},
	{
		slug:        "biet-dong-sai-gon",
		name:        "Biệt Động Sài Gòn",
		kind:        "show",
		year:        1986,
		description: "Bộ phim kinh điển tái hiện những chiến công thầm lặng của lực lượng Biệt động Sài Gòn.",
		posterURL:   "https://i.ytimg.com/vi/dA-DWa6LI8Y/hqdefault.jpg",
		remoteSrc:   vietnamSourceNguonC,
		links: []VietnamExternalLink{
			{Label: "YouTube", URL: "https://www.youtube.com/watch?v=dA-DWa6LI8Y"},
		},
	},
	{
		slug:        "trang-noi-day-gieng",
		name:        "Trăng Nơi Đáy Giếng",
		kind:        "movie",
		year:        2008,
		description: "Câu chuyện đầy xúc động về thân phận người phụ nữ Huế truyền thống trong gia đình.",
		posterURL:   "https://i.ytimg.com/vi/yr21n-Egdxk/hqdefault.jpg",
		remoteSrc:   vietnamSourceNguonC,
		links: []VietnamExternalLink{
			{Label: "YouTube", URL: "https://www.youtube.com/watch?v=yr21n-Egdxk"},
		},
	},
	{
		slug:        "van-bai-lat-ngua",
		name:        "Ván Bài Lật Ngửa",
		kind:        "show",
		year:        1982,
		description: "Loạt phim tình báo kinh điển xoay quanh nhà tình báo Nguyễn Thành Luân.",
		remoteSrc:   vietnamSourceKKPhim,
	},
	{
		slug:        "duong-ve-que-me",
		name:        "Đường Về Quê Mẹ",
		kind:        "movie",
		year:        1971,
		description: "Bộ phim điện ảnh cách mạng kinh điển về những người lính công binh mở đường trong chiến tranh.",
		posterURL:   "https://i.ytimg.com/vi/N8G6EXBE-Y0/hqdefault.jpg",
		links: []VietnamExternalLink{
			{Label: "YouTube", URL: "https://www.youtube.com/watch?v=N8G6EXBE-Y0"},
		},
	},
	{
		slug:        "thang-bom",
		name:        "Thằng Bờm",
		kind:        "movie",
		year:        1987,
		description: "Phim hài dân gian Việt Nam nổi tiếng lấy cảm hứng từ bài ca dao Thằng Bờm có cái quạt mo.",
		posterURL:   "https://i.ytimg.com/vi/4XmSGTxPkH8/hqdefault.jpg",
		links: []VietnamExternalLink{
			{Label: "YouTube", URL: "https://www.youtube.com/watch?v=4XmSGTxPkH8"},
		},
	},
	{
		slug:        "nguoi-ha-noi",
		name:        "Người Hà Nội",
		kind:        "show",
		year:        1996,
		description: "Bộ phim truyền hình kinh điển khắc họa đời sống những người lính trở về giữa lòng Hà Nội thập niên 1990.",
		posterURL:   "https://i.ytimg.com/vi/Fo-UNuGFIIk/hqdefault.jpg",
		links: []VietnamExternalLink{
			{Label: "YouTube", URL: "https://www.youtube.com/watch?v=Fo-UNuGFIIk"},
		},
	},
	{
		slug:        "nguoi-dep-tay-do",
		name:        "Người Đẹp Tây Đô",
		kind:        "show",
		year:        1996,
		description: "Câu chuyện cảm động về cuộc đời nhân vật Bạch Cúc từ tiểu thư Cần Thơ trở thành nữ chiến sĩ tình báo.",
		posterURL:   "https://i.ytimg.com/vi/m4q3Pw7QLvU/hqdefault.jpg",
		links: []VietnamExternalLink{
			{Label: "YouTube", URL: "https://www.youtube.com/watch?v=m4q3Pw7QLvU"},
		},
	},
	{
		slug:        "nhung-neo-duong-phu-sa",
		name:        "Những Nẻo Đường Phù Sa",
		kind:        "show",
		year:        1997,
		description: "Bộ phim truyền hình nổi tiếng về tuổi trẻ và tình yêu quê hương miền Tây Nam Bộ.",
		posterURL:   "https://i.ytimg.com/vi/GC75hrUdKBA/hqdefault.jpg",
		links: []VietnamExternalLink{
			{Label: "YouTube", URL: "https://www.youtube.com/watch?v=GC75hrUdKBA"},
		},
	},
	{
		slug:        "doi-dac-nhiem-nha-c21",
		name:        "Đội Đặc Nhiệm Nhà C21",
		kind:        "show",
		year:        1998,
		description: "Bộ phim thiếu nhi gắn liền với ký ức nhiều thế hệ về nhóm bạn nhỏ phá án ở khu tập thể C21.",
		posterURL:   "https://i.ytimg.com/vi/_gTo0Kkkgfo/hqdefault.jpg",
		links: []VietnamExternalLink{
			{Label: "VTVGo", URL: "https://vtvgo.vn/catalog/Q9osGkB3Wi"},
			{Label: "YouTube", URL: "https://www.youtube.com/playlist?list=PLm8YCCTGZf4WXfASOB_0-o_8eb5Y4AfWk"},
		},
	},
	{
		slug:        "ben-song-trang",
		name:        "Bến Sông Trăng",
		kind:        "show",
		year:        1998,
		description: "Bộ phim truyền hình kinh điển về tình yêu, gia đình và những biến cố bên bến sông xưa.",
		posterURL:   "https://i.ytimg.com/vi/wHDPoqdtQnE/hqdefault.jpg",
		links: []VietnamExternalLink{
			{Label: "YouTube", URL: "https://www.youtube.com/watch?v=wHDPoqdtQnE"},
		},
	},
	{
		slug:        "phia-truoc-la-bau-troi",
		name:        "Phía Trước Là Bầu Trời",
		kind:        "show",
		year:        2001,
		description: "Bộ phim truyền hình kinh điển về cuộc sống xóm trọ sinh viên xa nhà với Nguyệt, Nhung, Thương.",
		posterURL:   "https://i.ytimg.com/vi/RC26s9_VVGU/hqdefault.jpg",
		links: []VietnamExternalLink{
			{Label: "VTVGo", URL: "https://vtvgo.vn/catalog/Q9osGpr280"},
			{Label: "YouTube", URL: "https://www.youtube.com/watch?v=RC26s9_VVGU"},
		},
	},
	{
		slug:        "nhung-ngon-nen-trong-dem",
		name:        "Những Ngọn Nến Trong Đêm",
		kind:        "show",
		year:        2002,
		description: "Câu chuyện nghị lực vươn lên của Thanh Trúc trong gia đình và sự nghiệp thiết kế thời trang.",
		posterURL:   "https://i.ytimg.com/vi/eOHHpOEhzGw/hqdefault.jpg",
		links: []VietnamExternalLink{
			{Label: "VTVGo", URL: "https://vtvgo.vn/catalog/Q9osF214sa"},
			{Label: "YouTube", URL: "https://www.youtube.com/watch?v=eOHHpOEhzGw"},
		},
	},
	{
		slug:        "mui-ngo-gai",
		name:        "Mùi Ngò Gai",
		kind:        "show",
		year:        2006,
		description: "Bộ phim truyền hình kinh điển gắn liền với ký ức khán giả Việt về hành trình trưởng thành của Vy.",
		posterURL:   "https://i.ytimg.com/vi/VNuji9LMtDM/hqdefault.jpg",
		links: []VietnamExternalLink{
			{Label: "YouTube", URL: "https://www.youtube.com/watch?v=VNuji9LMtDM"},
		},
	},
}

// fetchClassicSupplemental pulls curated classics that sit outside page 1..4 of upstream catalogs,
// plus YouTube/VTVGo-backed entries for titles not yet hosted on free HLS mirrors.
func (s *VietnamService) fetchClassicSupplemental(ctx context.Context) []VietnamItem {
	// Skip live supplemental fetches when unit tests point to a mock base URL.
	if s.kkphimBase != "" || s.nguoncBase != "" || s.vsmovBase != "" {
		return nil
	}
	results := make([]VietnamItem, len(vnClassicSeeds))
	var wg sync.WaitGroup
	for i, seed := range vnClassicSeeds {
		if seed.remoteSrc == "" {
			results[i] = s.vnSeedToItem(seed)
			continue
		}
		wg.Add(1)
		go func(idx int, sd vnClassicSeed) {
			defer wg.Done()
			var (
				det VietnamDetail
				err error
			)
			if sd.remoteSrc == vietnamSourceKKPhim {
				det, err = s.fetchKKPhimDetail(ctx, sd.slug)
			} else {
				det, err = s.fetchNguonCDetail(ctx, sd.slug)
			}
			if err == nil && det.Slug != "" {
				if det.Year == 0 {
					det.Year = sd.year
				}
				if det.Poster == "" && sd.posterURL != "" {
					det.Poster = s.registerImage(sd.posterURL)
				}
				results[idx] = det.VietnamItem
				return
			}
			results[idx] = s.vnSeedToItem(sd)
		}(i, seed)
	}
	wg.Wait()
	return results
}

func (s *VietnamService) vnSeedToItem(sd vnClassicSeed) VietnamItem {
	poster := s.registerImage(sd.posterURL)
	return VietnamItem{
		Slug:       sd.slug,
		Source:     vietnamSourceClassic,
		Name:       sd.name,
		OriginName: sd.name,
		Kind:       sd.kind,
		Year:       sd.year,
		Quality:    "Classic",
		Language:   "Tiếng Việt",
		Poster:     poster,
		Backdrop:   poster,
	}
}

func (s *VietnamService) vnLookupClassicSeedDetail(slug string) (VietnamDetail, bool) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	for _, sd := range vnClassicSeeds {
		if sd.slug == slug {
			return VietnamDetail{
				VietnamItem:   s.vnSeedToItem(sd),
				Description:   sd.description,
				Countries:     []string{"Việt Nam"},
				Servers:       []VietnamServer{},
				ExternalLinks: append([]VietnamExternalLink(nil), sd.links...),
			}, true
		}
	}
	return VietnamDetail{}, false
}

func vnLookupClassicSeedLinks(slug string) []VietnamExternalLink {
	slug = strings.ToLower(strings.TrimSpace(slug))
	for _, sd := range vnClassicSeeds {
		if sd.slug == slug && len(sd.links) > 0 {
			return append([]VietnamExternalLink(nil), sd.links...)
		}
	}
	return nil
}

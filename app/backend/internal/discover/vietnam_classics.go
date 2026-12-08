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
	remoteSrc   string // optional real upstream source where this slug exists outside page 1..4
}

// Curated classic Vietnamese titles from the Harper's Bazaar Vietnam 25-film list
// so vintage classics that sit deeper in NguonC/KKPhim or lack free HLS mirrors
// still appear cleanly inside the Phim co section.
var vnClassicSeeds = []vnClassicSeed{
	{
		slug:        "lang-vu-dai-ngay-ay",
		name:        "Làng Vũ Đại Ngày Ấy",
		kind:        "movie",
		year:        1982,
		description: "Tác phẩm kinh điển chuyển thể từ các truyện ngắn Chí Phèo, Lão Hạc và Sống mòn của nhà văn Nam Cao.",
		remoteSrc:   vietnamSourceNguonC,
	},
	{
		slug:        "biet-dong-sai-gon",
		name:        "Biệt Động Sài Gòn",
		kind:        "show",
		year:        1986,
		description: "Bộ phim kinh điển tái hiện những chiến công thầm lặng của lực lượng Biệt động Sài Gòn.",
		remoteSrc:   vietnamSourceNguonC,
	},
	{
		slug:        "trang-noi-day-gieng",
		name:        "Trăng Nơi Đáy Giếng",
		kind:        "movie",
		year:        2008,
		description: "Câu chuyện đầy xúc động về thân phận người phụ nữ Huế truyền thống trong gia đình.",
		remoteSrc:   vietnamSourceNguonC,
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
	},
	{
		slug:        "thang-bom",
		name:        "Thằng Bờm",
		kind:        "movie",
		year:        1987,
		description: "Phim hài dân gian Việt Nam nổi tiếng lấy cảm hứng từ bài ca dao Thằng Bờm có cái quạt mo.",
	},
	{
		slug:        "nguoi-ha-noi",
		name:        "Người Hà Nội",
		kind:        "show",
		year:        1996,
		description: "Bộ phim truyền hình kinh điển khắc họa đời sống những người lính trở về giữa lòng Hà Nội thập niên 1990.",
	},
	{
		slug:        "nguoi-dep-tay-do",
		name:        "Người Đẹp Tây Đô",
		kind:        "show",
		year:        1996,
		description: "Câu chuyện cảm động về cuộc đời nhân vật Bạch Cúc từ tiểu thư Cần Thơ trở thành nữ chiến sĩ tình báo.",
	},
	{
		slug:        "nhung-neo-duong-phu-sa",
		name:        "Những Nẻo Đường Phù Sa",
		kind:        "show",
		year:        1997,
		description: "Bộ phim truyền hình nổi tiếng về tuổi trẻ và tình yêu quê hương miền Tây Nam Bộ.",
	},
	{
		slug:        "doi-dac-nhiem-nha-c21",
		name:        "Đội Đặc Nhiệm Nhà C21",
		kind:        "show",
		year:        1998,
		description: "Bộ phim thiếu nhi gắn liền với ký ức nhiều thế hệ về nhóm bạn nhỏ phá án ở khu tập thể C21.",
	},
	{
		slug:        "ben-song-trang",
		name:        "Bến Sông Trăng",
		kind:        "show",
		year:        1998,
		description: "Bộ phim truyền hình kinh điển về tình yêu, gia đình và những biến cố bên bến sông xưa.",
	},
	{
		slug:        "phia-truoc-la-bau-troi",
		name:        "Phía Trước Là Bầu Trời",
		kind:        "show",
		year:        2001,
		description: "Bộ phim truyền hình kinh điển về cuộc sống xóm trọ sinh viên xa nhà với Nguyệt, Nhung, Thương.",
	},
	{
		slug:        "nhung-ngon-nen-trong-dem",
		name:        "Những Ngọn Nến Trong Đêm",
		kind:        "show",
		year:        2002,
		description: "Câu chuyện nghị lực vươn lên của Thanh Trúc trong gia đình và sự nghiệp thiết kế thời trang.",
	},
	{
		slug:        "mui-ngo-gai",
		name:        "Mùi Ngò Gai",
		kind:        "show",
		year:        2006,
		description: "Bộ phim truyền hình kinh điển gắn liền với ký ức khán giả Việt về hành trình trưởng thành của Vy.",
	},
}

// fetchClassicSupplemental pulls curated classics that sit outside page 1..4 of upstream catalogs,
// plus clean metadata-only fallbacks for titles not yet hosted on free HLS mirrors.
func (s *VietnamService) fetchClassicSupplemental(ctx context.Context) []VietnamItem {
	// Skip live supplemental fetches when unit tests point to a mock base URL.
	if s.kkphimBase != "" || s.nguoncBase != "" || s.vsmovBase != "" {
		return nil
	}
	results := make([]VietnamItem, len(vnClassicSeeds))
	var wg sync.WaitGroup
	for i, seed := range vnClassicSeeds {
		if seed.remoteSrc == "" {
			results[i] = vnSeedToItem(seed)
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
				results[idx] = det.VietnamItem
				return
			}
			results[idx] = vnSeedToItem(sd)
		}(i, seed)
	}
	wg.Wait()
	return results
}

func vnSeedToItem(sd vnClassicSeed) VietnamItem {
	return VietnamItem{
		Slug:       sd.slug,
		Source:     vietnamSourceClassic,
		Name:       sd.name,
		OriginName: sd.name,
		Kind:       sd.kind,
		Year:       sd.year,
		Quality:    "Classic",
		Language:   "Tiếng Việt",
	}
}

func vnLookupClassicSeedDetail(slug string) (VietnamDetail, bool) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	for _, sd := range vnClassicSeeds {
		if sd.slug == slug {
			return VietnamDetail{
				VietnamItem: vnSeedToItem(sd),
				Description: sd.description,
				Countries:   []string{"Việt Nam"},
				Servers:     []VietnamServer{},
			}, true
		}
	}
	return VietnamDetail{}, false
}

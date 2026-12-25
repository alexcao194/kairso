package event

import (
	"slices"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/i18n"
)

// holidayNames are the holidays the migrations add, which the i18n catalogs translate.
var holidayNames = []string{
	"Giỗ Tổ Hùng Vương",
	"Lễ Giáng sinh",
	"Lễ Vu lan",
	"Ngày Cá tháng Tư",
	"Ngày Giải phóng miền Nam",
	"Ngày Giải phóng Thủ đô",
	"Ngày Halloween",
	"Ngày Nhà giáo Việt Nam",
	"Ngày Phụ nữ Việt Nam",
	"Ngày Quốc khánh",
	"Ngày Quốc khánh (Nghỉ thêm)",
	"Ngày Quốc tế Hạnh phúc",
	"Ngày Quốc tế Lao động",
	"Ngày Quốc tế Nam giới",
	"Ngày Quốc tế Người cao tuổi",
	"Ngày Quốc tế Phụ nữ",
	"Ngày Quốc tế Thiếu nhi",
	"Ngày Thành lập Quân đội Nhân dân Việt Nam",
	"Ngày Trái Đất",
	"Ngày Valentine",
	"Ông Công Ông Táo",
	"Tết Đoan ngọ",
	"Tết Dương lịch",
	"Tết Nguyên Đán (30 Tết)",
	"Tết Nguyên Đán (Mùng 1)",
	"Tết Nguyên Đán (Mùng 2)",
	"Tết Nguyên Đán (Mùng 3)",
	"Tết Trung thu",
}

// holidayName is the holiday's name in locale. One added to the database by hand has only its
// Vietnamese and English names.
func holidayName(locale string, h database.Holiday) string {
	if slices.Contains(holidayNames, h.Name) {
		return i18n.T(locale, h.Name)
	}
	if i18n.Normalize(locale) != i18n.Default && h.NameEn.String != "" {
		return h.NameEn.String
	}
	return h.Name
}

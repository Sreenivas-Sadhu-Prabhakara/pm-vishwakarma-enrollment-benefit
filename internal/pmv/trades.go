package pmv

// Trade is one of the 18 trades the scheme covers, as listed on the official
// portal (https://pmvishwakarma.gov.in/, read 29 December 2026). The portal
// lists sculptor and stone breaker as one entry; they are one trade here too.
type Trade struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Group string `json:"group"`
}

// Trades are the 18, in the portal's order.
func Trades() []Trade {
	return []Trade{
		{"carpenter", "Carpenter (Suthar)", "Wood based"},
		{"boat-maker", "Boat Maker", "Wood based"},
		{"armourer", "Armourer", "Iron / metal / stone based"},
		{"blacksmith", "Blacksmith (Lohar)", "Iron / metal / stone based"},
		{"hammer-toolkit-maker", "Hammer and Tool Kit Maker", "Iron / metal / stone based"},
		{"locksmith", "Locksmith", "Iron / metal / stone based"},
		{"sculptor-stone-breaker", "Sculptor (Moortikar, stone carver), Stone Breaker", "Iron / metal / stone based"},
		{"goldsmith", "Goldsmith (Sunar)", "Gold / silver based"},
		{"potter", "Potter (Kumhaar)", "Clay based"},
		{"cobbler", "Cobbler (Charmakar) / Shoesmith / Footwear Artisan", "Leather based"},
		{"mason", "Mason (Raajmistri)", "Architecture / construction"},
		{"basket-mat-broom-coir", "Basket / Mat / Broom Maker / Coir Weaver", "Others"},
		{"doll-toy-maker", "Doll & Toy Maker (Traditional)", "Others"},
		{"barber", "Barber (Naai)", "Others"},
		{"garland-maker", "Garland Maker (Malakaar)", "Others"},
		{"washerman", "Washerman (Dhobi)", "Others"},
		{"tailor", "Tailor (Darzi)", "Others"},
		{"fishing-net-maker", "Fishing Net Maker", "Others"},
	}
}

// TradeByCode finds a trade, or reports that the code is not one of the 18.
func TradeByCode(code string) (Trade, bool) {
	for _, t := range Trades() {
		if t.Code == code {
			return t, true
		}
	}
	return Trade{}, false
}

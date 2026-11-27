package main

type Tariff struct {
	Zone         string `json:"zone"`
	Title        string `json:"title"`
	PricePerHour int    `json:"pricePerHour"`
}

type Computer struct {
	Number  int    `json:"number"`
	Zone    string `json:"zone"`
	CPU     string `json:"cpu"`
	GPU     string `json:"gpu"`
	Monitor string `json:"monitor"`
}

type Price struct {
	Zone                 string `json:"zone"`
	Hours                int    `json:"hours"`
	PriceWithoutDiscount int    `json:"priceWithoutDiscount"`
	DiscountPercent      int    `json:"discountPercent"`
	Total                int    `json:"total"`
}

var tariffs = []Tariff{
	{Zone: "standard", Title: "Общий зал", PricePerHour: 120},
	{Zone: "vip", Title: "VIP-зал", PricePerHour: 200},
	{Zone: "bootcamp", Title: "Буткемп на 5 мест", PricePerHour: 900},
}

var computers = []Computer{
	{Number: 1, Zone: "standard", CPU: "Ryzen 5 5600", GPU: "RTX 3060", Monitor: "24\" 144 Гц"},
	{Number: 2, Zone: "standard", CPU: "Ryzen 5 5600", GPU: "RTX 3060", Monitor: "24\" 144 Гц"},
	{Number: 3, Zone: "standard", CPU: "Ryzen 5 5600", GPU: "RTX 3060", Monitor: "24\" 144 Гц"},
	{Number: 4, Zone: "vip", CPU: "Ryzen 7 7800X3D", GPU: "RTX 4070 Super", Monitor: "27\" 240 Гц"},
	{Number: 5, Zone: "vip", CPU: "Ryzen 7 7800X3D", GPU: "RTX 4070 Super", Monitor: "27\" 240 Гц"},
	{Number: 6, Zone: "bootcamp", CPU: "Core i7-14700K", GPU: "RTX 4080", Monitor: "27\" 360 Гц"},
}

func computersInZone(zone string) []Computer {
	result := []Computer{}
	for _, computer := range computers {
		if computer.Zone == zone {
			result = append(result, computer)
		}
	}
	return result
}

func calculatePrice(zone string, hours int) (Price, bool) {
	for _, tariff := range tariffs {
		if tariff.Zone != zone {
			continue
		}

		priceWithoutDiscount := tariff.PricePerHour * hours
		discountPercent := 0
		if hours >= 5 {
			discountPercent = 10
		}
		total := priceWithoutDiscount * (100 - discountPercent) / 100

		price := Price{
			Zone:                 zone,
			Hours:                hours,
			PriceWithoutDiscount: priceWithoutDiscount,
			DiscountPercent:      discountPercent,
			Total:                total,
		}
		return price, true
	}
	return Price{}, false
}

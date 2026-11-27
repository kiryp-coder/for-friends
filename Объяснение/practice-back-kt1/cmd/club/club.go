// «Бизнес-логика» клуба: данные о тарифах и компьютерах и расчёт цены.
// Отделена от main.go, чтобы HTTP (как принять запрос) не смешивался с логикой (что посчитать).
package main

// Tariff — тариф одной зоны клуба. Теги `json:"..."` задают имена полей в ответе.
type Tariff struct {
	Zone         string `json:"zone"`         // код зоны: standard, vip, bootcamp
	Title        string `json:"title"`        // название для людей
	PricePerHour int    `json:"pricePerHour"` // цена за час в рублях
}

// Computer — один компьютер в клубе.
type Computer struct {
	Number  int    `json:"number"`
	Zone    string `json:"zone"`
	CPU     string `json:"cpu"`
	GPU     string `json:"gpu"`
	Monitor string `json:"monitor"`
}

// Price — результат расчёта стоимости сеанса.
type Price struct {
	Zone                 string `json:"zone"`
	Hours                int    `json:"hours"`
	PriceWithoutDiscount int    `json:"priceWithoutDiscount"`
	DiscountPercent      int    `json:"discountPercent"`
	Total                int    `json:"total"`
}

// Данные клуба зашиты прямо в код: по заданию БАЗЫ ДАННЫХ НЕ ИСПОЛЬЗУЮТСЯ.
// Важно: данные только читаются и одинаковы во всех репликах. Поэтому неважно,
// какая реплика ответит, — ответ будет одинаковым. Сервис «без состояния» (stateless)
// — именно такие сервисы легко масштабировать копиями.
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

// computersInZone — обычный цикл: пройти по всем компьютерам и собрать те, что в нужной зоне.
func computersInZone(zone string) []Computer {
	// Пустой список, а не nil — чтобы в JSON было [], а не null.
	result := []Computer{}
	for _, computer := range computers {
		if computer.Zone == zone {
			result = append(result, computer)
		}
	}
	return result
}

// calculatePrice — посчитать цену. Возвращает (цена, true) или (пусто, false), если зоны нет.
func calculatePrice(zone string, hours int) (Price, bool) {
	for _, tariff := range tariffs {
		// Не та зона — переходим к следующему тарифу.
		if tariff.Zone != zone {
			continue
		}

		priceWithoutDiscount := tariff.PricePerHour * hours
		// Правило клуба: от 5 часов скидка 10%.
		discountPercent := 0
		if hours >= 5 {
			discountPercent = 10
		}
		// Целочисленная арифметика: например 1000 * 90 / 100 = 900.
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
	// Цикл закончился, а зона не нашлась.
	return Price{}, false
}

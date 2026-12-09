package repositories

import (
	"log"

	"mochi-house/internal/models"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// InitDB connects to PostgreSQL, runs GORM auto-migrations, and seeds initial catalog data.
func InitDB(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	err = db.AutoMigrate(
		&models.User{},
		&models.Category{},
		&models.Product{},
		&models.ProductImage{},
		&models.Flavor{},
		&models.GiftBox{},
		&models.GiftBoxItem{},
		&models.Cart{},
		&models.CartItem{},
		&models.Promotion{},
		&models.Order{},
		&models.OrderItem{},
		&models.Payment{},
	)
	if err != nil {
		return nil, err
	}

	seedInitialData(db)
	return db, nil
}

func seedInitialData(db *gorm.DB) {
	var catCount int64
	db.Model(&models.Category{}).Count(&catCount)
	if catCount == 0 {
		categories := []models.Category{
			{Name: "Classic Daifuku", Slug: "daifuku", Description: "Traditional soft rice cakes with sweet fillings"},
			{Name: "Ice Cream Mochi", Slug: "ice-cream", Description: "Chilled gelato wrapped in pillowy gyuhi"},
			{Name: "Seasonal Sakura", Slug: "seasonal", Description: "Limited-edition cherry blossom confections"},
			{Name: "Gift Sets", Slug: "gift-sets", Description: "Curated keepsake boxes for gifting"},
		}
		if err := db.Create(&categories).Error; err != nil {
			log.Printf("seed categories error: %v", err)
		}
	}

	flavors := []models.Flavor{
		{Name: "Sakura Blossom", JapaneseName: "桜もち", Description: "Delicate pickled cherry blossom leaf with sweet white bean paste.", ColorHex: "#F4C2C7", PriceAdjustment: 0.50, IsAvailable: true},
		{Name: "Uji Matcha", JapaneseName: "宇治抹茶", Description: "Ceremonial-grade Kyoto green tea ganache wrapped in pillowy mochi.", ColorHex: "#A8B99A", PriceAdjustment: 0.50, IsAvailable: true},
		{Name: "Ichigo Strawberry", JapaneseName: "いちご大福", Description: "Whole juicy strawberry nestled inside velvety red bean azuki paste.", ColorHex: "#E69AA5", PriceAdjustment: 0.75, IsAvailable: true},
		{Name: "Black Sesame", JapaneseName: "黒ごま", Description: "Nutty roasted kurogoma cream with a subtle toasted aroma.", ColorHex: "#6B625F", PriceAdjustment: 0.00, IsAvailable: true},
		{Name: "Yuzu Citrus", JapaneseName: "ゆず", Description: "Bright, aromatic Japanese yuzu curd with honeyed rice dough.", ColorHex: "#F6DF93", PriceAdjustment: 0.25, IsAvailable: true},
		{Name: "Hojicha Caramel", JapaneseName: "ほうじ茶", Description: "Slow-roasted green tea infused with silky salted kuromitsu caramel.", ColorHex: "#C4A484", PriceAdjustment: 0.25, IsAvailable: true},
		{Name: "Hokkaido Milk", JapaneseName: "北海道ミルク", Description: "Rich, creamy Hokkaido dairy custard in snow-soft gyuhi.", ColorHex: "#FFF3E2", PriceAdjustment: 0.00, IsAvailable: true},
		{Name: "Taro & Coconut", JapaneseName: "タロ芋", Description: "Earthy purple taro mousse balanced with sweet coconut cream.", ColorHex: "#D4B8DF", PriceAdjustment: 0.25, IsAvailable: true},
	}
	for _, f := range flavors {
		var existing models.Flavor
		if err := db.Where("name = ?", f.Name).First(&existing).Error; err == gorm.ErrRecordNotFound {
			if err := db.Create(&f).Error; err != nil {
				log.Printf("seed flavor %q error: %v", f.Name, err)
			}
		}
	}

	var prodCount int64
	db.Model(&models.Product{}).Count(&prodCount)
	if prodCount == 0 {
		var cats []models.Category
		db.Find(&cats)
		catBySlug := make(map[string]uint, len(cats))
		for _, c := range cats {
			catBySlug[c.Slug] = c.ID
		}

		seedProducts := []struct {
			product  models.Product
			imageURL string
		}{
			{
				product: models.Product{
					CategoryID:   catBySlug["seasonal"],
					Name:         "Sakura Blossom Daifuku",
					Slug:         "sakura-blossom-daifuku",
					Description:  "Hand-pounded pink mochi filled with smooth shiro-an white bean paste and wrapped in a fragrant salted sakura leaf.",
					Ingredients:  "Glutinous rice flour (mochiko), white kidney bean paste, cane sugar, salted cherry blossom leaf, beetroot extract.",
					Allergens:    "Prepared in a kitchen that handles dairy, soy, and sesame.",
					Price:        16.50,
					Stock:        28,
					IsFeatured:   true,
					IsBestseller: true,
					IsSeasonal:   true,
				},
				imageURL: "/images/mochi-sakura.jpg",
			},
			{
				product: models.Product{
					CategoryID:   catBySlug["daifuku"],
					Name:         "Kyoto Uji Matcha Truffle Mochi",
					Slug:         "kyoto-uji-matcha-truffle-mochi",
					Description:  "First-harvest Uji matcha dusted over pillowy mochi with a molten ceremonial green tea white-chocolate ganache center.",
					Ingredients:  "Mochiko, ceremonial Uji matcha, cream, white chocolate, cane sugar, potato starch.",
					Allergens:    "Contains dairy and soy.",
					Price:        18.00,
					Stock:        34,
					IsFeatured:   true,
					IsBestseller: true,
					IsSeasonal:   false,
				},
				imageURL: "/images/mochi-matcha.jpg",
			},
			{
				product: models.Product{
					CategoryID:   catBySlug["daifuku"],
					Name:         "Ichigo Strawberry Daifuku (4-Pack)",
					Slug:         "ichigo-strawberry-daifuku",
					Description:  "Fresh, ruby-red strawberries hand-wrapped in delicate Hokkaido azuki red bean paste and soft rice dough.",
					Ingredients:  "Fresh strawberries, Hokkaido azuki beans, glutinous rice flour, sugar, water.",
					Allergens:    "Naturally dairy-free & gluten-free.",
					Price:        19.50,
					Stock:        18,
					IsFeatured:   true,
					IsBestseller: true,
					IsSeasonal:   false,
				},
				imageURL: "/images/hero-strawberry-mochi.jpg",
			},
			{
				product: models.Product{
					CategoryID:   catBySlug["ice-cream"],
					Name:         "Yuzu & Honey Ice Cream Mochi",
					Slug:         "yuzu-honey-ice-cream-mochi",
					Description:  "Zesty Kochi yuzu gelato encased in ultra-thin, chewy gyuhi mochi that stays soft straight from the freezer.",
					Ingredients:  "Cream, yuzu juice, wildflower honey, glutinous rice flour, cane sugar.",
					Allergens:    "Contains dairy.",
					Price:        15.00,
					Stock:        42,
					IsFeatured:   false,
					IsBestseller: true,
					IsSeasonal:   true,
				},
				imageURL: "/images/mochi-yuzu.jpg",
			},
			{
				product: models.Product{
					CategoryID:   catBySlug["daifuku"],
					Name:         "Kurogoma Black Sesame Mochi",
					Slug:         "kurogoma-black-sesame-mochi",
					Description:  "Stone-ground roasted black sesame paste folded into silky custard and dusted with toasted kinako.",
					Ingredients:  "Roasted black sesame, glutinous rice flour, milk, roasted soybean flour (kinako), sugar.",
					Allergens:    "Contains sesame, soy, and dairy.",
					Price:        16.00,
					Stock:        22,
					IsFeatured:   false,
					IsBestseller: false,
					IsSeasonal:   false,
				},
				imageURL: "/images/mochi-chocolate.jpg",
			},
			{
				product: models.Product{
					CategoryID:   catBySlug["gift-sets"],
					Name:         "Hanami Celebration Gift Set",
					Slug:         "hanami-celebration-gift-set",
					Description:  "Twelve artisanal mochi presented in a traditional paulownia-inspired keepsake box tied with a blush silk ribbon.",
					Ingredients:  "Assorted artisanal mochi flavors including Sakura, Matcha, Yuzu, Strawberry, and Hojicha.",
					Allergens:    "Contains dairy, soy, and sesame.",
					Price:        38.00,
					Stock:        15,
					IsFeatured:   true,
					IsBestseller: false,
					IsSeasonal:   true,
				},
				imageURL: "/images/mochi-gift-box.jpg",
			},
		}

		for _, sp := range seedProducts {
			if sp.product.CategoryID == 0 {
				continue
			}
			p := sp.product
			p.Images = []models.ProductImage{
				{ImageURL: sp.imageURL, IsPrimary: true},
			}
			if err := db.Create(&p).Error; err != nil {
				log.Printf("seed product %q error: %v", p.Name, err)
			}
		}
	}

	var promoCount int64
	db.Model(&models.Promotion{}).Count(&promoCount)
	if promoCount == 0 {
		promos := []models.Promotion{
			{Code: "SAKURA10", Description: "10% off Seasonal Sakura Collection", DiscountPercent: 10, IsActive: true},
			{Code: "MATCHA15", Description: "15% off Matcha Favorites", DiscountPercent: 15, IsActive: true},
		}
		if err := db.Create(&promos).Error; err != nil {
			log.Printf("seed promotions error: %v", err)
		}
	}
}

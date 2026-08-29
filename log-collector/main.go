package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

var db *gorm.DB

type logVerisi struct {
	ID     int       `json:"id,omitempty" gorm:"primaryKey;autoIncrement"`
	Mesaj  string    `json:"message" gorm:"column:message"`
	Seviye string    `json:"level" gorm:"column:log_level"`
	Zaman  time.Time `json:"timestamp,omitempty" gorm:"column:created_at;autoCreateTime"`
	Servis string    `json:"service" gorm:"column:service_name"`
}

func (logVerisi) TableName() string {
	return "application_logs"
}

func main() {
	var err error

	dsn := "log_user:log_password@tcp(mysql-db:3306)/log_db?parseTime=true&loc=Local"
	for i := 0; i < 30; i++ {
		db, err = gorm.Open(mysql.Open(dsn), &gorm.Config{})
		if err == nil {
			sqlDB, _ := db.DB()
			err = sqlDB.Ping()
		}

		if err == nil {
			break
		}
		fmt.Printf("MySQL bağlantısı tekrar deneniyor %d/30 %v\n", i+1, err)
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		log.Fatalf("MySQL'e bağlanılamadı: %v", err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()

	fmt.Println("mysql bağlantısı başarılı.")
	if err := db.AutoMigrate(&logVerisi{}); err != nil {
		log.Fatal("Tablo oluştururken hata: %v", err)
	}
	fmt.Println("application_logs tablosu hazır.")
	//Kendime not:
	// Gin motorunu başlatıyoruz.
	// gin.Default(): Logger + Recovery ile gelir (her isteği terminale basar).
	// gin.New(): sadece istediğimiz middleware'leri ekleriz — GET /get-logs loglarını gizleyebiliriz.
	// gin.New() kullanıyoruz: gin.Default()'un aksine Logger middleware'i yok.
	// Kendi filtreleyici logger'ımızı ekliyoruz: sadece POST isteklerini göster,
	// GET /get-logs gibi polling isteklerini terminali kirletmesin.
	r := gin.New()
	r.Use(gin.Recovery()) // sunucu çökmelerini yakalar (hava yastığı)
	r.Use(gin.LoggerWithConfig(gin.LoggerConfig{
		SkipPaths: []string{"/get-logs"}, // bu endpoint'in loglarını bastırma
	}))

	//javascripttin istek atarken sorun yaşamaması için gerekli izin güncellemeleri yaptığım kısım:
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent) //tarayıcılar bazen kontrol amaçlı options isteği atıyormuş.Burda o isteğe karşı evet gelebilirsin onaylıyorum diyoruz ve options isteğini kapatıyoruz.Abort ile
			return
		}
		c.Next()
		//istek geldi mi ilk başta üsteki func e gidiyor bu nedenle alttaki collect ve get-logs a bakamıyor.Next() ise bu isteği alıp bir daha yolluyor ama alt tarafataki kodlar için
	})

	r.POST("/collect", logHandler)
	r.GET("/get-logs", getLogsHandler)

	fmt.Println("Log toplayici 8080 portunda baslatiliyor...")

	// Sunucuyu 8080 portundan ayağa kaldırıyoruz
	if err := r.Run(":8080"); err != nil { //portu dinliyor httpdeki listenserve gibi
		log.Fatalf("Sunucunun portunda problem çıktı: %v", err)
	}
}

func logHandler(c *gin.Context) {
	var yeniLogVerisi logVerisi

	//Kendime not:   c.ShouldBindJSON hem Body'yi okur (stream), hem çözümler (Decode), hem de struct'a bağlar.
	err := c.ShouldBindJSON(&yeniLogVerisi)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Generatorden gelen json formatı veya zorunlu alanlar hatalı"})
		return
	}
	sonuc := db.Create(&yeniLogVerisi)
	if sonuc.Error != nil {
		fmt.Println("Veritabanına logu yazarken hata oluştu:", sonuc.Error)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "log veritabanına yazılırken hata oluştu"})
		return
	}

	fmt.Printf("[KAYDEDİLDİ] Servis: %s | Seviye: %s | Mesaj: %s\n", yeniLogVerisi.Servis, yeniLogVerisi.Seviye, yeniLogVerisi.Mesaj)

	c.JSON(http.StatusCreated, gin.H{"message": "Log başarılı bir şekilde alındı"})
}

func getLogsHandler(c *gin.Context) {

	var loglar []logVerisi

	result := db.Order("created_at desc").Find(&loglar)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Veritabanında log okunurken hata ile karşılaştık"})
		return
	}

	c.JSON(http.StatusOK, loglar)

	//kendime not:
	// Okunan veri zaten ham JSON byte dizisi olduğu için, c.JSON yerine c.Data kullanarak

	//charset=utf-8: dünyadaki tüm harf emojileri kapsar benim jsonumda türkçe karakterler olduğu için bunu belirtiyorum.
}

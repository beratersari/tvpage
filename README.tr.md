[English](README.md) · Türkçe

# tvpage

Android TV ekranını aynı ağdaki telefondan veya bilgisayardan açan sayfa. Sayfa televizyonun içinde çalışır. Kurulumdan sonra bilgisayarın açık kalması gerekmez.

Televizyon tam kapanıp açılınca küçük bir açılış uygulaması sayfayı yeniden başlatır. Adres `http://odam2.local:8080`. Sayfada parola yok. Ağın kendi parolası yeter.

## Parçalar

`tvpage`, televizyonda kabuk kullanıcısı olarak çalışan Go sunucusudur. `0.0.0.0:8080` üzerinde sayfayı ve `/ws` görüntüsünü verir. Görüntü, resmi scrcpy 5.2 sunucusundan gelen H.264 akışının tarayıcıya fMP4 olarak verilmesidir. Ses yoktur.

`page.html` sayfanın kendisidir. Sunucuya gömülüdür.

`cmd/kick`, televizyonun kendi hata ayıklama kapısına bağlanan küçük istemcidir. Açılış uygulaması bunu `libkick.so` adıyla çalıştırır.

`boot/`, `com.odam2.boot` paketidir. Smali ile yazılmıştır. Açılışta kablosuz hata ayıklamayı açar ve sayfa çalışmıyorsa başlatır.

Resmi scrcpy sunucu jar'ı bu depoda yoktur. Cihazda `/data/local/tmp/scrcpy-server.jar` yolunda durur. Sürüm argümanı tam `5.2` olmak zorundadır.

## Sayfa

Telefon ve bilgisayar aynı sayfayı açar, farklı davranır.

Telefonda parmak, görüntünün üstündeki beyaz oku oynatır. Ok televizyon camında değil, telefondaki görüntünün üstündedir. Kısa dokunuş okun ucuna tıklar. Basılı tutup kaydırmak tek kaydırmadır. İki parmakla dikey kaydırma, okun olduğu yerde kaydırır.

Bilgisayarda işletim sisteminin imleci kullanılır. Tıklama, görüntüde imlecin altındaki noktaya gider. Sürüklemek tek kaydırmadır. Tekerlek veya izleme dörtgeninin kaydırması, imlecin olduğu yerde kaydırır. Hareket, tuş basılı değilken komut göndermez.

Klavye, televizyonda bir yazı alanı seçiliyse yazı gönderir. Enter, silme, sekme, kaçış ve ok tuşları tuş olayıdır. `ş ğ ö ü ı` televizyonun sanal klavyesinde karşılıksızdır; `ç` gider. Karşılıksız harf, yanındaki harfi düşürmesin diye tek başına gönderilir.

Ekranın altındaki düğmeler geri, ana sayfa, ses ve yönlerdir.

## Açılış

`com.odam2.boot` açılış yayınını dinler. Ön plan hizmeti `adb_enabled` ve `adb_wifi_enabled` ayarlarını gerekirse 1 yapar. İkisini de asla 0 yapmaz. Sonra `127.0.0.1` üzerindeki hata ayıklama kapısına kendi anahtarıyla bağlanır ve kabuk komutunu çalıştırır.

Komut, `tvpage` zaten çalışıyorsa ona dokunmaz. Çalışmıyorsa `/data/local/tmp/tvpage` sürecini başlatır. Sonuç `/data/local/tmp/odam2-boot.status` dosyasına yazılır.

Uygulamanın anahtarı, uygulamanın kendi dosya klasöründe üretilir. Bilgisayarın adb anahtarı televizyona konmaz. İlk bağlantıda televizyon “Her zaman izin ver” diyebileceğin bir pencere açabilir. Bu pencere bir kez kabul edildikten sonra aynı anahtar kayıtlı kalır.

Bu sette TCL açılış listesi yoktur. Uygulama standart `BOOT_COMPLETED` yolunu kullanır. Paket, kullanıcı bir kez açmadan açılış yayınını almaz.

## Derleme

Sayfa ve kick aynı modüldedir. İkisi de 32 bit ARM ister. `arm64` bu televizyonda çalışmaz. CGO kapalıdır. PIE kullanılmaz.

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags '-s -w' -o tvpage-arm .
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags '-s -w' -o boot/lib/armeabi-v7a/libkick.so ./cmd/kick
go test ./...
```

Açılış paketi apktool ile `boot/` klasöründen kurulur. `libkick.so` paketin içinde sıkıştırılmadan durur ve `lib` adıyla çıkar. Çünkü uygulama klasörü çoğu zaman çalıştırılamaz, çıkarılan yerel kütüphane klasörü çalıştırılabilir.

Paketi, daha önce kurulan uygulamayla aynı imzayla imzala. İmza deposu bu git deposunda değildir. Farklı imza, kurulu uygulamanın üzerine yazılmasını engeller. Uygulama silinirse içindeki adb anahtarı da gider ve izin penceresi yeniden çıkar.

`WRITE_SECURE_SETTINGS` kurulunca kabuktan verilir:

```sh
adb shell pm grant com.odam2.boot android.permission.WRITE_SECURE_SETTINGS
adb shell am start -n com.odam2.boot/.Main
```

## Doğrulama

Tam Android yeniden başlatması denendi. Ağ geldikten kısa süre sonra açılış uygulaması kablosuz hata ayıklamayı açtı, kayıtlı anahtarla `127.0.0.1:5555` kapısına bağlandı ve sayfayı başlattı. Yeni bir izin penceresi çıkmadı. `http://odam2.local:8080` yanıt verdi.

Bu açılışta TLS kapısı boştu. Düz 5555 kapısı kullanıldı. TLS kodu istemcide durur ve yalnızca döngüsel adreste konuşur. O yol bu cihazda canlı denenmedi.

Kumandanın yalnızca ekranı uyuttuğu kapanış, açılış yayını üretmeyebilir. Tam kapanıp Android'in yeniden kalktığı durumda yol çalıştı.

## Ekran kapalıyken

Fiş takılıyken sayfa durur. Kumanda ekranı kapatırsa televizyonun işlemcisi uyumaz. Aynı adres açılır. Sayfadaki **Televizyon aç/kapa** düğmesi ekran açıksa kapatır, kapalıysa açar. Sayfa ikisinde de durur.

Fiş çekilince her şey durur. Fiş geri takılınca televizyon Android'i yeniden başlatırsa açılış uygulaması sayfayı tekrar kaldırır. Bunu tam yeniden başlatmayla denedik. Fişin kendisi, televizyon fişte otomatik açılacak şekilde ayarlıysa aynı yolu kullanır.

## Sınırlar

Sayfayı herkes, televizyonla aynı ağdaysa açabilir. Parola bilerek yoktur.

Her açılışta kablosuz hata ayıklama yeniden açılır. Bu ağda daha önce izin almış bir bilgisayar tekrar bağlanabilir.

Ekran görüntüsünü normal bir uygulama alamaz. `tvpage` kabuk kullanıcısı olarak kalmak zorundadır.

Önyükleyici açılmaz. Açmak televizyonu siler ve bozabilir.

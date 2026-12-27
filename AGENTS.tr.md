[English](AGENTS.md) · Türkçe

# Ajan notları

Bu depo herkese açıktır. İçine kişisel bilgi, ağ adresi, MAC, bilgisayar adı, hesap, parola, anahtar veya imza deposu koyma. Günlüğe veya sohbete de yazma.

Kurulu uygulamanın imzası deponun dışındadır: `~/Library/Application Support/tvpage/odam2-boot.keystore` ve yanındaki `odam2-boot.pass`. Parolayı yazdırma. Depoya kopyalama. Güncellemeyi bu anahtarla imzala. Yeni anahtar, kurulu paketin üzerine yazılmaz. Silmek, uygulamanın içindeki adb anahtarını da siler.

## Televizyon

Cihaz 32 bit ARM'dir. `GOARCH=arm GOARM=7 CGO_ENABLED=0`. PIE derleme kullanma. `arm64` ikili çalışmaz.

`tvpage` kabuk kullanıcısıdır ve `/data/local/tmp/tvpage` yolundadır. Ekranı ancak bu kullanıcı alabilir. Uygulama UID'si `app_process` ile ekran alamaz. Çalışan `tvpage` sürecini öldürme. Başlatma komutu `pidof` ile korunur.

scrcpy jar'ı `/data/local/tmp/scrcpy-server.jar` yolundadır. Resmi 5.2 sunucusudur. İlk argüman tam `5.2` kalır. `cleanup=false`. Jar'ı değiştirme.

`adb_enabled` ve `adb_wifi_enabled` yalnız 1 yazılır, hiç 0 yazılmaz. `adbd` yeniden başlatılmaz. `adb tcpip` çalıştırılmaz. `persist.adb.tcp.port` bu sette kalıcı olmaz. `service call adb` yok. Hata ayıklama anahtarlarını temizleme. Temizlemek bilgisayarın bağlantısını keser.

Bilgisayarın `~/.android/adbkey` özel anahtarını televizyona koyma. `kick` kendi anahtarını uygulamanın dosya klasöründe üretir. `-key` ile bilgisayarın anahtarını televizyona işaret etme.

TLS'de `InsecureSkipVerify` yalnız her iki kontrol de döngüsel adres dedikten sonra durur. Döngüsel olmayan yere TLS açma. Sunucu sertifikasının CN değeri `Adb` olmalıdır. İstemci sertifikası her istekte gönderilir. adb'nin CA listesi gerçek yayıncı adı değildir.

ADB imzası: sunucunun 20 baytlık jetonu zaten SHA-1 özetidir. Üzerine bir daha `sha1.Sum` uygulanmaz. `rsa.SignPKCS1v15` jetonun kendisini, `crypto.SHA1` ile imzalar. SHA-1 burada parola için değil, adb'nin `RSA_verify(NID_sha1)` denetimi içindir.

İzin penceresini kodla kapatma, tuş veya dokunuş basma. Kullanıcı “Her zaman izin ver” der. Pencere açıkken istemciyi öldürme. Bekleme süresi bunun için uzundur.

Açılış hizmeti en fazla iki bağlantı dener ve yaklaşık on beş dakika bekler. Kapı yoksa üç saniyede bir bakar. Ayar yazma en fazla otuz saniyede birdir.

`libkick.so` adı `lib` ile başlamak zorundadır. `nativeLibraryDir` içinden çalıştırılır. Sıkıştırılmadan paketlenir.

TCL `AppBootPolicy` sağlayıcısı bu sette yoktur. O sağlayıcıya yazma. `appops AUTO_START` da yoktur.

`WRITE_SECURE_SETTINGS` ancak `pm grant` ile verilir. Kök veya önyükleyici ile aşma.

Paketi bir kez başlatmadan açılış yayını gelmez. `stopped` kalkmalıdır. Yeniden başlatmayı kullanıcı istemeden yapma. Başlatmak ekrandakini keser.

Fabrika bölümlerine yazma. `ip_unprivileged_port_start` düşürme. mDNS offload açma veya sıfırlama. `net.hostname` boş kalır. mDNS `SO_REUSEPORT` değeri bu çekirdekte 15'tir. Linux başlığındaki ad taşınmaz.

Ses seviyesini değiştirme. Deneme için 24 veya 25 tuşunu gönderme. Canlı görüntüye yazı veya dokunuş enjekte etme.

`power` ekran açıksa 223, kapalıysa 224 gönderir. `wake` yalnız 224'tür. 26 genel tuş yoluna girmez. 26 kartın gücünü kesebilir ve sayfa düşer. 223 ve 224 de genel tuş yoluna eklenmez.

Açılış hizmeti `odam2:host` kısmi uyanıklık kilidini tutar ve kendini durdurmaz. `sleep_timeout` -1 kalır. `tv_idle_standby_time` kısaltılmaz. Bu ikisi ekran kapanınca sayfanın düşmemesi içindir. Fiş çekilince süreç yine ölür. Fiş takılınca açılış yayını sayfayı başlatır.

## Sayfa

Parola ekleme. Kullanıcı ağ parolasının yettiğini söyledi. Köken, isteğin `Host` değeriyle aynı olmalıdır. Başka köken `/ws` açamaz.

İzinli tuşlar: 3, 4, 19, 20, 21, 22, 23, 24, 25, 61, 66, 67. 112 yoktur. Kabuk komutu serbest değildir. `input` yalnız `tap`, `swipe`, `keyevent` ve `text` ile gider.

Telefon yolu göreli imleçtir. İnce imleç (`mouse` ve `pen`, izleme dörtgeni dahil) mutlak noktadır. Bu iki yolu birleştirme. İnce imleçte beyaz ok gizlidir. Dokunuş okun sınıfına `on` ekleyince ok yine görünür.

Tuş basılı değilken `mousemove` komut göndermez. Farede yalnız birincil tuş geçerlidir. Ctrl ile tekerlek tarayıcı kısayoludur ve yutulmaz.

`metaKey`, `Dead`, `Unidentified`, `keyCode` 229 ve `isComposing` yok sayılır. Ctrl, AltGr değilse yok sayılır. Tek karakterlik tuşlar kısa bir tamponla `text` olur. Özel tuştan önce tampon boşalır.

`ş ğ ö ü ı` sanal klavyede yoktur. Onları ASCII parçasıyla birleştirme. `ç` ve `Ç` klavyededir.

Görüntü koordinatı `wm size` mantıksal boyutudur. Fiziksel panel boyutuyla `input tap` verme.

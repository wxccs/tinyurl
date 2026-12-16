package i18n

import (
	"fmt"
	"strings"
)

type emailTemplate struct {
	verifySubject string
	verifyBody    string
	resetSubject  string
	resetBody     string
}

var emailTemplates = map[string]emailTemplate{
	"en": {
		verifySubject: "Verify your TinyURL email address",
		verifyBody:    "Hello %s,\n\nPlease verify your email address by opening the link below:\n\n%s\n\nThis link expires in %d hours. If you did not create an account, you can ignore this email.\n",
		resetSubject:  "Reset your TinyURL password",
		resetBody:     "Hello %s,\n\nA password reset was requested for your TinyURL account. Open the link below to choose a new password:\n\n%s\n\nThis link expires in %d minutes. If you did not request this, you can ignore this email.\n",
	},
	"zh": {
		verifySubject: "验证你的 TinyURL 邮箱地址",
		verifyBody:    "你好 %s，\n\n请打开以下链接验证你的邮箱地址：\n\n%s\n\n此链接将在 %d 小时后过期。如果这不是你创建的账号，请忽略此邮件。\n",
		resetSubject:  "重置你的 TinyURL 密码",
		resetBody:     "你好 %s，\n\n有人请求重置你的 TinyURL 账号密码。请打开以下链接设置新密码：\n\n%s\n\n此链接将在 %d 分钟后过期。如果这不是你发起的请求，请忽略此邮件。\n",
	},
	"zh-Hant": {
		verifySubject: "驗證你的 TinyURL 電子郵件地址",
		verifyBody:    "你好 %s，\n\n請開啟以下連結驗證你的電子郵件地址：\n\n%s\n\n此連結將在 %d 小時後過期。如果這不是你建立的帳號，請忽略此郵件。\n",
		resetSubject:  "重設你的 TinyURL 密碼",
		resetBody:     "你好 %s，\n\n有人要求重設你的 TinyURL 帳號密碼。請開啟以下連結設定新密碼：\n\n%s\n\n此連結將在 %d 分鐘後過期。如果這不是你發起的請求，請忽略此郵件。\n",
	},
	"hi": {
		verifySubject: "अपना TinyURL ईमेल पता सत्यापित करें",
		verifyBody:    "नमस्ते %s,\n\nकृपया नीचे दिए गए लिंक को खोलकर अपना ईमेल पता सत्यापित करें:\n\n%s\n\nयह लिंक %d घंटे में समाप्त हो जाएगा। यदि आपने खाता नहीं बनाया है, तो इस ईमेल को अनदेखा करें।\n",
		resetSubject:  "अपना TinyURL पासवर्ड रीसेट करें",
		resetBody:     "नमस्ते %s,\n\nआपके TinyURL खाते के पासवर्ड को रीसेट करने का अनुरोध किया गया है। नया पासवर्ड चुनने के लिए नीचे दिया गया लिंक खोलें:\n\n%s\n\nयह लिंक %d मिनट में समाप्त हो जाएगा। यदि आपने यह अनुरोध नहीं किया है, तो इस ईमेल को अनदेखा करें।\n",
	},
	"es": {
		verifySubject: "Verifica tu dirección de correo de TinyURL",
		verifyBody:    "Hola %s:\n\nVerifica tu dirección de correo abriendo el siguiente enlace:\n\n%s\n\nEste enlace caduca en %d horas. Si no creaste una cuenta, puedes ignorar este correo.\n",
		resetSubject:  "Restablece tu contraseña de TinyURL",
		resetBody:     "Hola %s:\n\nSe solicitó restablecer la contraseña de tu cuenta de TinyURL. Abre el siguiente enlace para elegir una nueva contraseña:\n\n%s\n\nEste enlace caduca en %d minutos. Si no realizaste esta solicitud, puedes ignorar este correo.\n",
	},
	"fr": {
		verifySubject: "Vérifiez votre adresse e-mail TinyURL",
		verifyBody:    "Bonjour %s,\n\nVeuillez vérifier votre adresse e-mail en ouvrant le lien ci-dessous :\n\n%s\n\nCe lien expire dans %d heures. Si vous n'avez pas créé de compte, vous pouvez ignorer cet e-mail.\n",
		resetSubject:  "Réinitialisez votre mot de passe TinyURL",
		resetBody:     "Bonjour %s,\n\nUne réinitialisation du mot de passe de votre compte TinyURL a été demandée. Ouvrez le lien ci-dessous pour choisir un nouveau mot de passe :\n\n%s\n\nCe lien expire dans %d minutes. Si vous n'êtes pas à l'origine de cette demande, vous pouvez ignorer cet e-mail.\n",
	},
	"ar": {
		verifySubject: "تحقق من عنوان بريدك الإلكتروني في TinyURL",
		verifyBody:    "مرحبًا %s،\n\nيرجى التحقق من عنوان بريدك الإلكتروني بفتح الرابط أدناه:\n\n%s\n\nتنتهي صلاحية هذا الرابط خلال %d ساعة. إذا لم تنشئ حسابًا، يمكنك تجاهل هذه الرسالة.\n",
		resetSubject:  "إعادة تعيين كلمة مرور TinyURL",
		resetBody:     "مرحبًا %s،\n\nتم طلب إعادة تعيين كلمة مرور حسابك في TinyURL. افتح الرابط أدناه لاختيار كلمة مرور جديدة:\n\n%s\n\nتنتهي صلاحية هذا الرابط خلال %d دقيقة. إذا لم تطلب ذلك، يمكنك تجاهل هذه الرسالة.\n",
	},
	"pt": {
		verifySubject: "Verifique seu endereço de e-mail do TinyURL",
		verifyBody:    "Olá %s,\n\nVerifique seu endereço de e-mail abrindo o link abaixo:\n\n%s\n\nEste link expira em %d horas. Se você não criou uma conta, pode ignorar este e-mail.\n",
		resetSubject:  "Redefina sua senha do TinyURL",
		resetBody:     "Olá %s,\n\nFoi solicitada a redefinição da senha da sua conta TinyURL. Abra o link abaixo para escolher uma nova senha:\n\n%s\n\nEste link expira em %d minutos. Se você não solicitou isso, pode ignorar este e-mail.\n",
	},
	"ru": {
		verifySubject: "Подтвердите адрес электронной почты TinyURL",
		verifyBody:    "Здравствуйте, %s!\n\nПодтвердите адрес электронной почты, открыв ссылку ниже:\n\n%s\n\nСсылка действует %d часов. Если вы не создавали аккаунт, проигнорируйте это письмо.\n",
		resetSubject:  "Сброс пароля TinyURL",
		resetBody:     "Здравствуйте, %s!\n\nБыл запрошен сброс пароля вашей учётной записи TinyURL. Перейдите по ссылке ниже, чтобы задать новый пароль:\n\n%s\n\nСсылка действует %d минут. Если вы не отправляли запрос, проигнорируйте это письмо.\n",
	},
	"ja": {
		verifySubject: "TinyURL のメールアドレスを確認してください",
		verifyBody:    "%s さん\n\n以下のリンクを開いてメールアドレスを確認してください：\n\n%s\n\nこのリンクの有効期限は %d 時間です。心当たりがない場合は、このメールを無視してください。\n",
		resetSubject:  "TinyURL のパスワードをリセット",
		resetBody:     "%s さん\n\nTinyURL アカウントのパスワードリセットが要求されました。以下のリンクを開いて新しいパスワードを設定してください：\n\n%s\n\nこのリンクの有効期限は %d 分です。心当たりがない場合は、このメールを無視してください。\n",
	},
	"de": {
		verifySubject: "Bestätigen Sie Ihre TinyURL-E-Mail-Adresse",
		verifyBody:    "Hallo %s,\n\nbitte bestätigen Sie Ihre E-Mail-Adresse, indem Sie den untenstehenden Link öffnen:\n\n%s\n\nDieser Link läuft in %d Stunden ab. Falls Sie kein Konto erstellt haben, können Sie diese E-Mail ignorieren.\n",
		resetSubject:  "Setzen Sie Ihr TinyURL-Passwort zurück",
		resetBody:     "Hallo %s,\n\nfür Ihr TinyURL-Konto wurde eine Passwortzurücksetzung angefordert. Öffnen Sie den untenstehenden Link, um ein neues Passwort zu wählen:\n\n%s\n\nDieser Link läuft in %d Minuten ab. Falls Sie dies nicht angefordert haben, können Sie diese E-Mail ignorieren.\n",
	},
	"ko": {
		verifySubject: "TinyURL 이메일 주소를 확인하세요",
		verifyBody:    "%s님, 안녕하세요.\n\n아래 링크를 열어 이메일 주소를 확인해 주세요:\n\n%s\n\n이 링크는 %d시간 후에 만료됩니다. 계정을 만들지 않았다면 이 이메일을 무시해 주세요.\n",
		resetSubject:  "TinyURL 비밀번호 재설정",
		resetBody:     "%s님, 안녕하세요.\n\nTinyURL 계정의 비밀번호 재설정이 요청되었습니다. 아래 링크를 열어 새 비밀번호를 설정해 주세요:\n\n%s\n\n이 링크는 %d분 후에 만료됩니다. 요청하지 않았다면 이 이메일을 무시해 주세요.\n",
	},
	"vi": {
		verifySubject: "Xác minh địa chỉ email TinyURL của bạn",
		verifyBody:    "Xin chào %s,\n\nVui lòng xác minh địa chỉ email bằng cách mở liên kết bên dưới:\n\n%s\n\nLiên kết này hết hạn sau %d giờ. Nếu bạn không tạo tài khoản, hãy bỏ qua email này.\n",
		resetSubject:  "Đặt lại mật khẩu TinyURL của bạn",
		resetBody:     "Xin chào %s,\n\nĐã có yêu cầu đặt lại mật khẩu tài khoản TinyURL của bạn. Mở liên kết bên dưới để chọn mật khẩu mới:\n\n%s\n\nLiên kết này hết hạn sau %d phút. Nếu bạn không yêu cầu, hãy bỏ qua email này.\n",
	},
	"tr": {
		verifySubject: "TinyURL e-posta adresinizi doğrulayın",
		verifyBody:    "Merhaba %s,\n\nLütfen aşağıdaki bağlantıyı açarak e-posta adresinizi doğrulayın:\n\n%s\n\nBu bağlantının süresi %d saat içinde dolar. Hesap oluşturmadıysanız bu e-postayı yok sayabilirsiniz.\n",
		resetSubject:  "TinyURL şifrenizi sıfırlayın",
		resetBody:     "Merhaba %s,\n\nTinyURL hesabınız için şifre sıfırlama istendi. Yeni şifre belirlemek için aşağıdaki bağlantıyı açın:\n\n%s\n\nBu bağlantının süresi %d dakika içinde dolar. Bu isteği siz yapmadıysanız bu e-postayı yok sayabilirsiniz.\n",
	},
	"it": {
		verifySubject: "Verifica il tuo indirizzo email TinyURL",
		verifyBody:    "Ciao %s,\n\nverifica il tuo indirizzo email aprendo il link seguente:\n\n%s\n\nQuesto link scade tra %d ore. Se non hai creato un account, puoi ignorare questa email.\n",
		resetSubject:  "Reimposta la tua password TinyURL",
		resetBody:     "Ciao %s,\n\nè stata richiesta la reimpostazione della password del tuo account TinyURL. Apri il link seguente per scegliere una nuova password:\n\n%s\n\nQuesto link scade tra %d minuti. Se non hai effettuato questa richiesta, puoi ignorare questa email.\n",
	},
	"th": {
		verifySubject: "ยืนยันอีเมล TinyURL ของคุณ",
		verifyBody:    "สวัสดี %s\n\nโปรดยืนยันที่อยู่อีเมลของคุณโดยเปิดลิงก์ด้านล่าง:\n\n%s\n\nลิงก์นี้จะหมดอายุใน %d ชั่วโมง หากคุณไม่ได้สร้างบัญชี โปรดเพิกเฉยต่ออีเมลนี้\n",
		resetSubject:  "รีเซ็ตรหัสผ่าน TinyURL ของคุณ",
		resetBody:     "สวัสดี %s\n\nมีการขอรีเซ็ตรหัสผ่านสำหรับบัญชี TinyURL ของคุณ เปิดลิงก์ด้านล่างเพื่อเลือกรหัสผ่านใหม่:\n\n%s\n\nลิงก์นี้จะหมดอายุใน %d นาที หากคุณไม่ได้ขอ โปรดเพิกเฉยต่ออีเมลนี้\n",
	},
	"pl": {
		verifySubject: "Zweryfikuj swój adres e-mail TinyURL",
		verifyBody:    "Witaj %s,\n\nZweryfikuj swój adres e-mail, otwierając poniższy link:\n\n%s\n\nTen link wygaśnie za %d godzin. Jeśli nie utworzono konta, zignoruj tę wiadomość.\n",
		resetSubject:  "Zresetuj hasło TinyURL",
		resetBody:     "Witaj %s,\n\nPoproszono o zresetowanie hasła do Twojego konta TinyURL. Otwórz poniższy link, aby ustawić nowe hasło:\n\n%s\n\nTen link wygaśnie za %d minut. Jeśli nie zlecono tego żądania, zignoruj tę wiadomość.\n",
	},
	"uk": {
		verifySubject: "Підтвердіть адресу електронної пошти TinyURL",
		verifyBody:    "Вітаємо, %s!\n\nПідтвердьте адресу електронної пошти, відкривши посилання нижче:\n\n%s\n\nЦе посилання дійсне %d годин. Якщо ви не створювали акаунт, проігноруйте цей лист.\n",
		resetSubject:  "Скидання пароля TinyURL",
		resetBody:     "Вітаємо, %s!\n\nБуло запитано скидання пароля вашого акаунта TinyURL. Відкрийте посилання нижче, щоб задати новий пароль:\n\n%s\n\nЦе посилання дійсне %d хвилин. Якщо ви не надсилали запит, проігноруйте цей лист.\n",
	},
	"ro": {
		verifySubject: "Verifică adresa de e-mail TinyURL",
		verifyBody:    "Bună %s,\n\nTe rugăm să verifici adresa de e-mail deschizând linkul de mai jos:\n\n%s\n\nAcest link expiră în %d ore. Dacă nu ai creat un cont, poți ignora acest e-mail.\n",
		resetSubject:  "Resetează parola TinyURL",
		resetBody:     "Bună %s,\n\nA fost solicitată resetarea parolei contului tău TinyURL. Deschide linkul de mai jos pentru a alege o parolă nouă:\n\n%s\n\nAcest link expiră în %d minute. Dacă nu ai făcut această solicitare, poți ignora acest e-mail.\n",
	},
	"nl": {
		verifySubject: "Verifieer je TinyURL-e-mailadres",
		verifyBody:    "Hallo %s,\n\nVerifieer je e-mailadres door de onderstaande link te openen:\n\n%s\n\nDeze link verloopt over %d uur. Als je geen account hebt aangemaakt, kun je deze e-mail negeren.\n",
		resetSubject:  "Stel je TinyURL-wachtwoord opnieuw in",
		resetBody:     "Hallo %s,\n\nEr is een wachtwoordreset aangevraagd voor je TinyURL-account. Open de onderstaande link om een nieuw wachtwoord te kiezen:\n\n%s\n\nDeze link verloopt over %d minuten. Als je dit niet hebt aangevraagd, kun je deze e-mail negeren.\n",
	},
	"hu": {
		verifySubject: "Erősítsd meg a TinyURL e-mail-címedet",
		verifyBody:    "Helló %s!\n\nKérjük, erősítsd meg az e-mail-címedet az alábbi link megnyitásával:\n\n%s\n\nEz a link %d óra múlva lejár. Ha nem te hoztál létre fiókot, hagyd figyelmen kívül ezt az e-mailt.\n",
		resetSubject:  "Állítsd vissza a TinyURL-jelszavadat",
		resetBody:     "Helló %s!\n\nJelszó-visszaállítást kértek a TinyURL-fiókodhoz. Nyisd meg az alábbi linket az új jelszó beállításához:\n\n%s\n\nEz a link %d perc múlva lejár. Ha nem te kérted, hagyd figyelmen kívül ezt az e-mailt.\n",
	},
	"id": {
		verifySubject: "Verifikasi alamat email TinyURL Anda",
		verifyBody:    "Halo %s,\n\nSilakan verifikasi alamat email Anda dengan membuka tautan di bawah ini:\n\n%s\n\nTautan ini kedaluwarsa dalam %d jam. Jika Anda tidak membuat akun, abaikan email ini.\n",
		resetSubject:  "Atur ulang kata sandi TinyURL Anda",
		resetBody:     "Halo %s,\n\nPermintaan pengaturan ulang kata sandi untuk akun TinyURL Anda telah dibuat. Buka tautan di bawah ini untuk memilih kata sandi baru:\n\n%s\n\nTautan ini kedaluwarsa dalam %d menit. Jika Anda tidak meminta ini, abaikan email ini.\n",
	},
	"ms": {
		verifySubject: "Sahkan alamat e-mel TinyURL anda",
		verifyBody:    "Hai %s,\n\nSila sahkan alamat e-mel anda dengan membuka pautan di bawah:\n\n%s\n\nPautan ini akan tamat tempoh dalam %d jam. Jika anda tidak mencipta akaun, anda boleh mengabaikan e-mel ini.\n",
		resetSubject:  "Tetapkan semula kata laluan TinyURL anda",
		resetBody:     "Hai %s,\n\nPermintaan tetapan semula kata laluan untuk akaun TinyURL anda telah dibuat. Buka pautan di bawah untuk memilih kata laluan baharu:\n\n%s\n\nPautan ini akan tamat tempoh dalam %d minit. Jika anda tidak membuat permintaan ini, anda boleh mengabaikan e-mel ini.\n",
	},
	"sv": {
		verifySubject: "Verifiera din TinyURL-e-postadress",
		verifyBody:    "Hej %s,\n\nVerifiera din e-postadress genom att öppna länken nedan:\n\n%s\n\nLänken upphör att gälla om %d timmar. Om du inte skapade ett konto kan du ignorera detta e-postmeddelande.\n",
		resetSubject:  "Återställ ditt TinyURL-lösenord",
		resetBody:     "Hej %s,\n\nEn återställning av lösenordet för ditt TinyURL-konto har begärts. Öppna länken nedan för att välja ett nytt lösenord:\n\n%s\n\nLänken upphör att gälla om %d minuter. Om du inte begärde detta kan du ignorera detta e-postmeddelande.\n",
	},
	"cs": {
		verifySubject: "Ověřte svou e-mailovou adresu TinyURL",
		verifyBody:    "Dobrý den, %s,\n\nOvěřte prosím svou e-mailovou adresu otevřením odkazu níže:\n\n%s\n\nTento odkaz vyprší za %d hodin. Pokud jste si účet nevytvořili, tento e-mail můžete ignorovat.\n",
		resetSubject:  "Obnovte své heslo k TinyURL",
		resetBody:     "Dobrý den, %s,\n\nBylo požádáno o obnovení hesla vašeho účtu TinyURL. Otevřete odkaz níže a zvolte nové heslo:\n\n%s\n\nTento odkaz vyprší za %d minut. Pokud jste o to nežádali, tento e-mail můžete ignorovat.\n",
	},
	"bn": {
		verifySubject: "আপনার TinyURL ইমেল ঠিকানা যাচাই করুন",
		verifyBody:    "নমস্কার %s,\n\nনিচের লিঙ্কটি খুলে আপনার ইমেল ঠিকানা যাচাই করুন:\n\n%s\n\nএই লিঙ্কটি %d ঘণ্টা পরে মেয়াদোত্তীর্ণ হবে। আপনি যদি অ্যাকাউন্ট না তৈরি করেন, তাহলে এই ইমেলটি উপেক্ষা করতে পারেন।\n",
		resetSubject:  "আপনার TinyURL পাসওয়ার্ড রিসেট করুন",
		resetBody:     "নমস্কার %s,\n\nআপনার TinyURL অ্যাকাউন্টের পাসওয়ার্ড রিসেট করার অনুরোধ করা হয়েছে। নতুন পাসওয়ার্ড বেছে নিতে নিচের লিঙ্কটি খুলুন:\n\n%s\n\nএই লিঙ্কটি %d মিনিট পরে মেয়াদোত্তীর্ণ হবে। আপনি যদি এই অনুরোধ না করেন, তাহলে এই ইমেলটি উপেক্ষা করতে পারেন।\n",
	},
	"ta": {
		verifySubject: "உங்கள் TinyURL மின்னஞ்சல் முகவரியைச் சரிபார்க்கவும்",
		verifyBody:    "வணக்கம் %s,\n\nகீழே உள்ள இணைப்பைத் திறந்து உங்கள் மின்னஞ்சல் முகவரியைச் சரிபார்க்கவும்:\n\n%s\n\nஇந்த இணைப்பு %d மணி நேரத்தில் காலாவதியாகும். நீங்கள் கணக்கை உருவாக்கவில்லை என்றால், இந்த மின்னஞ்சலைப் புறக்கணிக்கலாம்.\n",
		resetSubject:  "உங்கள் TinyURL கடவுச்சொல்லை மீட்டமைக்கவும்",
		resetBody:     "வணக்கம் %s,\n\nஉங்கள் TinyURL கணக்கிற்கான கடவுச்சொல் மீட்டமைப்பு கோரப்பட்டுள்ளது. புதிய கடவுச்சொல்லைத் தேர்ந்தெடுக்க கீழே உள்ள இணைப்பைத் திறக்கவும்:\n\n%s\n\nஇந்த இணைப்பு %d நிமிடங்களில் காலாவதியாகும். நீங்கள் இதைக் கோரவில்லை என்றால், இந்த மின்னஞ்சலைப் புறக்கணிக்கலாம்.\n",
	},
	"fa": {
		verifySubject: "نشانی ایمیل TinyURL خود را تأیید کنید",
		verifyBody:    "سلام %s،\n\nلطفاً با باز کردن پیوند زیر نشانی ایمیل خود را تأیید کنید:\n\n%s\n\nاین پیوند پس از %d ساعت منقضی می‌شود. اگر حسابی ایجاد نکرده‌اید، می‌توانید این ایمیل را نادیده بگیرید.\n",
		resetSubject:  "بازنشانی گذرواژه TinyURL",
		resetBody:     "سلام %s،\n\nدرخواست بازنشانی گذرواژه برای حساب TinyURL شما ثبت شده است. برای انتخاب گذرواژه جدید پیوند زیر را باز کنید:\n\n%s\n\nاین پیوند پس از %d دقیقه منقضی می‌شود. اگر این درخواست را نداده‌اید، می‌توانید این ایمیل را نادیده بگیرید.\n",
	},
	"ur": {
		verifySubject: "اپنا TinyURL ای میل پتہ تصدیق کریں",
		verifyBody:    "ہیلو %s،\n\nبراہ کرم نیچے دیا گیا لنک کھول کر اپنا ای میل پتہ تصدیق کریں:\n\n%s\n\nیہ لنک %d گھنٹوں میں ختم ہو جائے گا۔ اگر آپ نے اکاؤنٹ نہیں بنایا تو اس ای میل کو نظر انداز کر سکتے ہیں۔\n",
		resetSubject:  "اپنا TinyURL پاس ورڈ دوبارہ ترتیب دیں",
		resetBody:     "ہیلو %s،\n\nآپ کے TinyURL اکاؤنٹ کے پاس ورڈ کو دوبارہ ترتیب دینے کی درخواست کی گئی ہے۔ نیا پاس ورڈ منتخب کرنے کے لیے نیچے دیا گیا لنک کھولیں:\n\n%s\n\nیہ لنک %d منٹوں میں ختم ہو جائے گا۔ اگر آپ نے یہ درخواست نہیں کی تو اس ای میل کو نظر انداز کر سکتے ہیں۔\n",
	},
	"el": {
		verifySubject: "Επαληθεύστε τη διεύθυνση email σας στο TinyURL",
		verifyBody:    "Γεια σας %s,\n\nΠαρακαλούμε επαληθεύστε τη διεύθυνση email σας ανοίγοντας τον παρακάτω σύνδεσμο:\n\n%s\n\nΟ σύνδεσμος λήγει σε %d ώρες. Αν δεν δημιουργήσατε λογαριασμό, μπορείτε να αγνοήσετε αυτό το email.\n",
		resetSubject:  "Επαναφορά κωδικού πρόσβασης TinyURL",
		resetBody:     "Γεια σας %s,\n\nΖητήθηκε επαναφορά του κωδικού πρόσβασης για τον λογαριασμό σας στο TinyURL. Ανοίξτε τον παρακάτω σύνδεσμο για να ορίσετε νέο κωδικό:\n\n%s\n\nΟ σύνδεσμος λήγει σε %d λεπτά. Αν δεν υποβάλατε εσείς το αίτημα, μπορείτε να αγνοήσετε αυτό το email.\n",
	},
	"he": {
		verifySubject: "אמת את כתובת הדוא״ל שלך ב-TinyURL",
		verifyBody:    "שלום %s,\n\nיש לאמת את כתובת הדוא״ל על ידי פתיחת הקישור שלהלן:\n\n%s\n\nהקישור יפוג בעוד %d שעות. אם לא יצרת חשבון, ניתן להתעלם מהודעה זו.\n",
		resetSubject:  "איפוס סיסמת TinyURL",
		resetBody:     "שלום %s,\n\nהתקבלה בקשה לאיפוס הסיסמה של חשבון TinyURL שלך. יש לפתוח את הקישור שלהלן כדי לבחור סיסמה חדשה:\n\n%s\n\nהקישור יפוג בעוד %d דקות. אם לא ביקשת זאת, ניתן להתעלם מהודעה זו.\n",
	},
}

var supportedLanguageOrder = []string{
	"en", "zh", "zh-Hant", "hi", "es", "fr", "ar", "pt", "ru", "ja", "de", "ko",
	"vi", "tr", "it", "th", "pl", "uk", "ro", "nl", "hu", "id", "ms", "sv",
	"cs", "bn", "ta", "fa", "ur", "el", "he",
}

var supportedLanguages = func() map[string]string {
	m := make(map[string]string, len(supportedLanguageOrder))
	for _, code := range supportedLanguageOrder {
		m[strings.ToLower(code)] = code
	}
	return m
}()

func SupportedLanguages() []string {
	out := make([]string, len(supportedLanguageOrder))
	copy(out, supportedLanguageOrder)
	return out
}

func NormalizeLanguage(code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	if canonical, ok := supportedLanguages[strings.ToLower(code)]; ok {
		return canonical
	}
	parts := strings.Split(code, "-")
	primary := strings.ToLower(parts[0])
	region := ""
	if len(parts) > 1 {
		region = strings.ToUpper(parts[1])
	}
	if primary == "zh" {
		switch region {
		case "TW", "HK", "MO":
			return "zh-Hant"
		default:
			return "zh"
		}
	}
	if canonical, ok := supportedLanguages[primary]; ok {
		return canonical
	}
	return ""
}

func ResolveLanguage(code string) string {
	if normalized := NormalizeLanguage(code); normalized != "" {
		return normalized
	}
	return "en"
}

func ParseAcceptLanguage(header string) string {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" || part == "*" {
			continue
		}
		if idx := strings.Index(part, ";"); idx >= 0 {
			part = strings.TrimSpace(part[:idx])
		}
		if normalized := NormalizeLanguage(part); normalized != "" {
			return normalized
		}
	}
	return "en"
}

func VerificationEmail(lang, username, link string, ttlHours int) (string, string) {
	tpl := templateFor(lang)
	return tpl.verifySubject, fmt.Sprintf(tpl.verifyBody, username, link, ttlHours)
}

func PasswordResetEmail(lang, username, link string, ttlMinutes int) (string, string) {
	tpl := templateFor(lang)
	return tpl.resetSubject, fmt.Sprintf(tpl.resetBody, username, link, ttlMinutes)
}

func templateFor(lang string) emailTemplate {
	if normalized := NormalizeLanguage(lang); normalized != "" {
		if tpl, ok := emailTemplates[normalized]; ok {
			return tpl
		}
	}
	return emailTemplates["en"]
}

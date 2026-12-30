<h1 align="center">DayZ Server Manager</h1>

<p align="center">
  <b>One file. One panel. Your whole DayZ server.</b><br>
  Один файл. Одна панель. Весь ваш сервер DayZ.
</p>

<p align="center">
  <a href="docs/trailer/dayz-server-manager-en.mp4"><img src="docs/trailer/preview.webp" alt="DayZ Server Manager — trailer" width="880"></a>
</p>

<p align="center">
  <b>▶ <a href="docs/trailer/dayz-server-manager-en.mp4">Watch the trailer</a></b> (1:10, with sound)
  &nbsp;·&nbsp;
  <b>▶ <a href="docs/trailer/dayz-server-manager-ru.mp4">Смотреть трейлер</a></b> (1:10, со звуком)
</p>

<p align="center">
  <a href="https://github.com/AristarhUcolov/DayZ-Server-Manager/releases/latest"><img src="https://img.shields.io/github/v/release/AristarhUcolov/DayZ-Server-Manager?label=release&color=ff7a2e" alt="Latest release"></a>
  <a href="https://github.com/AristarhUcolov/DayZ-Server-Manager/releases"><img src="https://img.shields.io/github/downloads/AristarhUcolov/DayZ-Server-Manager/total?color=2ea44f" alt="Downloads"></a>
  <img src="https://img.shields.io/badge/Windows%20%2B%20Linux-supported-4c8bf5" alt="Windows and Linux">
  <img src="https://img.shields.io/badge/languages-23-8a63d2" alt="23 languages">
  <a href="LICENSE.md"><img src="https://img.shields.io/badge/license-free%20for%20personal%20use-lightgrey" alt="License"></a>
</p>

<p align="center">
  <b><a href="https://github.com/AristarhUcolov/DayZ-Server-Manager/releases/latest">Download / Скачать</a></b>
  &nbsp;·&nbsp; <a href="#english">English</a>
  &nbsp;·&nbsp; <a href="#русский">Русский</a>
  &nbsp;·&nbsp; <a href="CHANGELOG.md">Changelog</a>
</p>

<p align="center"><sub>Author: Aristarh Ucolov — © 2026. All rights reserved.</sub></p>

---

# Русский

[English version ↓](#english)

**DayZ Server Manager** — панель управления выделенным сервером DayZ в одном
файле. Положите его рядом с `DayZServer_x64.exe` и запустите: сервер, моды,
лут, карты, игроки и рестарты настраиваются на экране. Без Блокнота, без
`.bat`, без правки XML вручную.

- **Windows и Linux** — приложение в собственном окне или панель в браузере
- **51 страница**, **23 языка** интерфейса, инструкция из **23 глав** для новичков
- **Бесплатно** для личного использования

### Начать за три шага

1. Скачайте архив для своей системы из
   [последнего выпуска](https://github.com/AristarhUcolov/DayZ-Server-Manager/releases/latest):
   `dayz-manager-windows.zip` или `dayz-manager-linux.tar.gz`.
2. Распакуйте его в папку сервера DayZ. Сервера ещё нет? Возьмите пустую папку:
   панель сама скачает сервер через SteamCMD.
3. Запустите программу. Она спросит язык, откуда брать моды и кто может
   открывать панель, а дальше поведёт список «Первые шаги» на главной.

| файл | как выглядит |
|------|--------------|
| `dayz-manager-panel.exe` / `dayz-manager-panel-linux` | **Приложение** — панель в собственном окне, значок в трее; при закрытии окна сервер DayZ можно оставить работать |
| `dayz-manager-web.exe` / `dayz-manager-web-linux` | **Браузерная** — консоль и панель во вкладке браузера; подходит и для VPS без рабочего стола |

<p align="center">
  <img src="docs/img/ru/dashboard.webp" alt="Панель управления DayZ Server Manager" width="900">
</p>

<table>
  <tr>
    <td width="50%"><img src="docs/img/ru/admin.webp" alt="Админ-панель"><br>
      <b>Админ-панель</b> — идущая игра на карте: вылечить, телепортировать, выдать вещи, создать машину, сменить погоду</td>
    <td width="50%"><img src="docs/img/ru/newdayz.webp" alt="Новинки DayZ"><br>
      <b>Новинки DayZ</b> — чего не хватает вашему серверу после обновлений игры и что есть на других картах</td>
  </tr>
  <tr>
    <td><img src="docs/img/ru/mods.webp" alt="Моды"><br>
      <b>Моды</b> — установить, включить и обновить одним щелчком; ключи и порядок загрузки панель берёт на себя</td>
    <td><img src="docs/img/ru/loadout.webp" alt="Набор игрока"><br>
      <b>Набор игрока</b> — персонаж со слотами: одежда, оружие с обвесами, клавиши быстрого доступа</td>
  </tr>
  <tr>
    <td><img src="docs/img/ru/zones.webp" alt="Карта, нарисованная по файлам сервера"><br>
      <b>Карты</b> — мир нарисован по файлам вашего же сервера; зоны, точки событий и спавна правятся прямо на нём</td>
    <td><img src="docs/img/ru/seasons.webp" alt="Праздники"><br>
      <b>Праздники</b> — Новый год, Хэллоуин и другие включаются в свои дни и сами уходят</td>
  </tr>
  <tr>
    <td><img src="docs/img/ru/arena.webp" alt="Арена"><br>
      <b>Арена</b> — пять режимов боя на круге карты; игрокам ничего не нужно скачивать</td>
    <td><img src="docs/img/ru/wipe.webp" alt="Вайпы"><br>
      <b>Вайпы</b> — при следующем перезапуске, с предупреждением или по календарю; старый мир можно вернуть</td>
  </tr>
  <tr>
    <td><img src="docs/img/ru/types.webp" alt="Редактор types.xml"><br>
      <b>Лут</b> — types.xml таблицей: поиск, правка на месте, быстрый буст, отмена</td>
    <td><img src="docs/img/ru/attachments.webp" alt="Редактор обвесов"><br>
      <b>Обвесы</b> — оружие нарисовано со своими слотами, рядом настоящие проценты спавна</td>
  </tr>
</table>

<details>
<summary><b>Ещё 14 страниц в картинках</b></summary>
<br>
<table>
  <tr>
    <td width="50%"><img src="docs/img/ru/servers.webp" alt="Серверы"><br>
      <b>Серверы</b> — несколько серверов в одной панели, у каждого своя папка, настройки и порты</td>
    <td width="50%"><img src="docs/img/ru/players.webp" alt="Игроки"><br>
      <b>Игроки</b> — кто сейчас онлайн, баны с причиной и сроком, обращения к админам, килфид</td>
  </tr>
  <tr>
    <td><img src="docs/img/ru/vehicles.webp" alt="Транспорт"><br>
      <b>Транспорт</b> — машина с деталями на своих местах, цвета, багажник, топливо при появлении</td>
    <td><img src="docs/img/ru/objects.webp" alt="Свои постройки"><br>
      <b>Свои постройки</b> — из DayZ Editor и Expansion, без мода, каждый объект на карте</td>
  </tr>
  <tr>
    <td><img src="docs/img/ru/safezones.webp" alt="Безопасные зоны"><br>
      <b>Безопасные зоны</b> — круги, где игроки не ранят друг друга, и защита нового персонажа</td>
    <td><img src="docs/img/ru/messages.webp" alt="Сообщения сервера"><br>
      <b>Сообщения сервера</b> — приветствие, сообщения по времени, отсчёт до рестарта</td>
  </tr>
  <tr>
    <td><img src="docs/img/ru/weather.webp" alt="Погода и время"><br>
      <b>Погода</b> — готовые варианты, ручная настройка и плавность перехода</td>
    <td><img src="docs/img/ru/gameplay.webp" alt="Геймплей картинками"><br>
      <b>Геймплей</b> — cfggameplay.json картинками: темнота ночей, температуры, выносливость</td>
  </tr>
  <tr>
    <td><img src="docs/img/ru/globals.webp" alt="Глобальные переменные картинками"><br>
      <b>Глобальные</b> — стиль сервера одним щелчком, заражённые, состояние лута, таймеры</td>
    <td><img src="docs/img/ru/server.webp" alt="Настройки сервера картинками"><br>
      <b>Сервер</b> — камера, прицел, голосовой чат и очередь входа картинками</td>
  </tr>
  <tr>
    <td><img src="docs/img/ru/serverupdate.webp" alt="Обновление сервера"><br>
      <b>Обновление сервера</b> — установка и обновление DayZ Server через SteamCMD, ваши правки сохраняются</td>
    <td><img src="docs/img/ru/validator.webp" alt="Валидатор"><br>
      <b>Валидатор</b> — находит ошибки в файлах и исправляет то, что можно исправить без риска</td>
  </tr>
  <tr>
    <td><img src="docs/img/ru/guide.webp" alt="Инструкция для новичков"><br>
      <b>Инструкция</b> — пошаговые объяснения со снимком страницы и переходом прямо на неё</td>
    <td><img src="docs/img/ru/settings.webp" alt="Настройки менеджера"><br>
      <b>Настройки</b> — доступ и вход в панель, рестарты, бэкапы, Discord</td>
  </tr>
</table>
</details>

## Последнее обновление — 1.3.5, «Обновление 2027»

- **Админ-панель** для идущей игры: игроки на карте, лечение, телепорт, выдача
  вещей, техника, погода и команды в чате. Игрокам ничего не нужно скачивать.
- **Новинки DayZ**: чего не хватает вашему серверу после обновлений игры — и
  предметы других карт.
- **Новые рисунки** во всей панели, а главная страница начинается с вашего
  сервера.
- **Настройки сохраняются, пока сервер работает**, и вступают в силу при
  следующем перезапуске. Полоса вверху показывает, что ждёт.
- **Активный профиль настроек** виден рядом с именем сервера и меняется в два
  щелчка.
- **Вайпы** без остановки сервера и по календарю, **рестарт** можно перенести
  или отменить во время отсчёта.
- **Праздники** и **Свои постройки** — ещё две новые страницы. **Приветствие и
  сообщения от панели**, **приоритет в очереди**, **обращения к админам** через
  `#toadmin`, **причины смерти**.
- **Моды**: страница остаётся на месте, автоматическая проверка снова работает
  после серии падений и показывает, что делает; новая версия скачивается, пока
  люди играют.
- **Исправлено**: случайные падения панели в Windows, `messages.xml` на Linux,
  потерянные дни недели в расписаниях, профили и бэкапы другой карты, чтение
  админ-лога и многое другое.

Все изменения по версиям — в [CHANGELOG.md](CHANGELOG.md#русский).

## Что умеет

**Сервер**
- Запуск, остановка и рестарты по времени, по интервалу или по расходу памяти,
  с предупреждениями в игре; при желании — только когда сервер пуст.
- Поднимает сервер после падения и показывает причину: какой мод, какая ошибка,
  какая строка лога. После трёх падений подряд делает паузу, а не крутит
  бесконечный цикл.
- Ставит и обновляет сам DayZ Server через SteamCMD: вручную, при рестарте или
  автоматически. Ваши правки в файлах возвращаются на место, новая версия от
  Bohemia лежит рядом для сравнения.
- Профили настроек («PvP на выходные» и «обычный PvE»): переключение при
  рестарте, в том числе по расписанию.
- Вайп всего или только мира, один раз или по календарю; бэкапы мира при
  рестартах и возврат старого мира.
- Несколько серверов в одной панели.

**Моды**
- Источник на выбор: клиент игры, своя папка или прямо Мастерская Steam через
  SteamCMD, без клиента.
- Ключи, порядок загрузки, `-serverMod`, имена в нижнем регистре для Linux —
  панель следит за этим сама. Ключ удаляется, только если он больше никому не
  нужен.
- Миссии, транспорт и лут из модов подключаются со страниц панели; отдельная
  проверка показывает, какие предметы мода не попали в экономику.

**Админ-панель**
- Игроки, техника, время и погода идущей игры на одной странице: вылечить,
  телепортировать, заморозить, выдать предмет или набор, посмотреть инвентарь,
  создать или починить машину, убрать заражённых.
- Те же действия — командами в чате игры для назначенных админов; в самой игре
  страница открывается в браузере оверлея Steam (Shift+Tab).
- Работает через серверный мод панели, игроки ничего не скачивают; всё, что
  сделано, записывается в журнал.

**Лут и экономика**
- `types.xml` таблицей, свои файлы предметов, пресеты спавна, буст ×2 / ×1.5 /
  ×0.5 с возвратом к исходным числам, поиск «Где найти».
- Новинки DayZ: сравнение с текущими файлами Bohemia — что появилось в игре с
  тех пор, как создан ваш список, и предметы других карт; добавляется то, что
  вы отметите.
- Обвесы, случайные пресеты и транспорт — рисунком со слотами и настоящими
  шансами вместо весов.
- События, глобальные переменные, погода и время, `cfggameplay.json` — с
  подсказками простыми словами.

**Карты**
- Карта рисуется по файлам вашего сервера: рельеф, вода, леса, дороги, здания и
  названия. Работает и с модовыми картами; закрытые файлы платных карт не
  вскрываются — для них рисуется схема.
- На карте правятся точки событий, спавн игроков, заражённые и безопасные зоны,
  арена, свои постройки. Живая карта показывает, где игроки сейчас, тепловая —
  где они погибают.

**Игроки**
- База из админ-лога: время в игре, смены ников, убийства и причины смерти,
  заметки и список наблюдения, лидерборд.
- Баны, вайтлист и приоритет в очереди по ID или ссылке на профиль Steam; кик и
  личные сообщения; чат в реальном времени и его история с поиском.
- Арена и безопасные зоны работают через серверный мод панели — игрокам ничего
  скачивать не нужно.

**Надёжность**
- Валидатор проверяет файлы и связи между ними; авто-исправление не трогает то,
  что использует игра.
- Копия каждого файла перед записью, сравнение версий и возврат одной кнопкой,
  бэкапы по расписанию, страница здоровья сервера.
- Discord: свой канал для каждого вида сообщений и итоги дня.

**Доступ**
- По умолчанию панель видна только на этом компьютере. Домашнюю сеть и интернет
  вы открываете сами; для интернета обязателен вход по паролю.
- HTTPS на том же порту, проброс портов роутера, проверка «видно ли панель
  снаружи», удобная вёрстка для телефона.

**Языки**: English, Русский, Deutsch, Français, Español, Italiano, Português,
Polski, Čeština, Magyar, Nederlands, Svenska, Moldovenească, Türkçe, العربية,
हिन्दी, ไทย, Tiếng Việt, Bahasa Indonesia, 中文, 繁體中文, 日本語, 한국어. Новая
установка открывается на языке браузера.

## Установка и запуск

**Windows.** Распакуйте `dayz-manager-windows.zip` в папку сервера, рядом с
`DayZServer_x64.exe`, и запустите `dayz-manager-panel.exe` (приложение) или
`dayz-manager-web.exe` (браузер, адрес `http://127.0.0.1:8787/`).

**Linux.** Распакуйте `dayz-manager-linux.tar.gz` в папку сервера, рядом с
`DayZServer`. С рабочим столом один раз выполните в этой папке:

```bash
chmod +x dayz-manager-panel-linux
./dayz-manager-panel-linux -install
```

Менеджер появится в меню приложений. Без рабочего стола (VPS по SSH):

```bash
chmod +x dayz-manager-web-linux
./dayz-manager-web-linux -no-browser -bind 0.0.0.0
```

Повторный запуск не создаёт второй менеджер, а показывает уже открытую панель.
Файлы правьте в любое время: DayZ прочтёт их при следующем перезапуске.

<details>
<summary><b>Подробнее об окне приложения и о Linux</b></summary>

**Окно приложения.** На Windows `dayz-manager-panel` показывает панель во
встроенном окне Microsoft Edge WebView2 (в Windows 10/11 он уже установлен),
со значком в трее, запоминает размер и положение окна и при первом запуске
предлагает добавить себя в меню «Пуск» и на рабочий стол (`-install` /
`-uninstall` делают то же из командной строки). Если WebView2 нет, панель
предложит скачать его у Microsoft, а пока откроется в Edge/Chrome в режиме
приложения или в обычном браузере. На Linux панель открывается в собственном
окне приложения на движке WebKitGTK — он есть почти в любом рабочем столе
(пакет `libwebkit2gtk-4.1-0` в Debian / Ubuntu / Mint); без него — в Chrome /
Chromium / Edge / Brave в режиме `--app` или в браузере. Без рабочего стола
(VPS по SSH) приложение просто печатает адрес панели.

**Файл не открывается двойным щелчком (Linux).** Браузер сохраняет скачанный
файл без права на запуск, а GNOME Files и многие другие файловые менеджеры
вообще не запускают программы двойным щелчком. После `-install` запускайте
менеджер из меню приложений; `-uninstall` убирает ярлыки. Если при запуске без
терминала что-то пойдёт не так, ошибка и адрес панели покажутся в окне
(zenity / kdialog), а не потеряются.

**Имена файлов (Linux).** Linux-сервер DayZ требует, чтобы имена папок и файлов
модов были в нижнем регистре. Менеджер делает это сам при установке и
обновлении, а на странице **Моды** отмечает проблемы.
</details>

<details>
<summary><b>Запуск вместе с системой: systemd и служба Windows</b></summary>

**Linux.** Пример юнита systemd (`/etc/systemd/system/dayz-manager.service`):

```ini
[Unit]
Description=DayZ Server Manager
After=network-online.target

[Service]
User=dayz
WorkingDirectory=/home/dayz/server
ExecStart=/home/dayz/server/dayz-manager-web-linux -no-browser -bind 0.0.0.0
# SIGTERM получает только менеджер: он сам корректно останавливает DayZ (#shutdown)
KillMode=mixed
TimeoutStopSec=90
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload && sudo systemctl enable --now dayz-manager
```

**Windows.** Проще всего включить Настройки → Общие → «Автозапуск». Для
сервера, на который никто не входит, подойдёт браузерная сборка как служба через
[NSSM](https://nssm.cc/):

```bat
nssm install DayZManager "C:\DayZServer\dayz-manager-web.exe"
nssm set DayZManager AppDirectory "C:\DayZServer"
nssm set DayZManager AppParameters "-bind 0.0.0.0 -no-browser"
nssm set DayZManager Start SERVICE_AUTO_START
nssm start DayZManager
```

Панель будет доступна по `http://<сервер>:8787/` сразу после загрузки Windows.
Прежде чем открывать её наружу, включите вход по паролю и проверьте удалённый
доступ: Настройки → Доступ и безопасность.
</details>

<details>
<summary><b>Флаги командной строки</b></summary>

| флаг           | по умолчанию | назначение                                          |
|----------------|--------------|-----------------------------------------------------|
| `-port`        | `8787`       | Порт панели. Если занят другой программой, берётся следующий свободный. |
| `-bind`        | *(из настроек)* | Адрес привязки. Пусто = следует режиму доступа: `127.0.0.1` для Local, `0.0.0.0` для LAN. |
| `-no-browser`  | `false`      | Только `dayz-manager-web`: не открывать браузер при запуске. |
| `-reset-login` | `false`      | Выключить вход в панель (забыли пароль) и запуститься как обычно. |
| `-set-login ИМЯ` | —          | Включить вход в панель для этого имени (пароль спросит в терминале) и запуститься — для сервера без рабочего стола. |
| `-exposure РЕЖИМ` | —         | Сохранить режим доступа к панели до старта: `local`, `lan` или `internet` (для `internet` нужен вход). |
| `-install`    | —            | Linux: добавить менеджер в меню приложений и на рабочий стол и выйти (`-uninstall` убирает). |
| `-autostart`  | `false`      | Запуск вместе с компьютером: без браузера, приложение — только в трее. Ставит переключатель Настройки → Общие → Автозапуск. |
| `-dir ПАПКА`  | *(папка запуска или программы)* | Папка сервера DayZ, если менеджер лежит в другом месте. |
| `-version`     | —            | Напечатать версию и выйти.                          |
</details>

## Сборка из исходников

Готовые файлы лежат в выпусках, собирать их самим не обязательно. Для сборки
нужен Go 1.23+; версию, которой собраны выпуски, команда `go` скачает сама.

```bash
go build -o dayz-manager-web.exe ./cmd/manager
go build -o dayz-manager-panel.exe ./cmd/panel
```

<details>
<summary><b>Сборка выпуска, иконка, устройство проекта</b></summary>

**Сборка выпуска.** Флаги `-s -w` убирают таблицу символов и отладочные данные
DWARF — это ~3,4 МБ, которые не нужны при запуске. На поведение и на
трассировку паники они не влияют (Go берёт имена функций и номера строк из
`pclntab`, а его эти флаги не трогают), поэтому отчёт о падении от
пользователя остаётся таким же подробным. **Файлы в GitHub Releases собраны
именно так.** `-H windowsgui` у приложения убирает окно консоли:

```bash
python tools/build_release.py           # все четыре файла + dayz-manager-linux.tar.gz + dayz-manager-windows.zip
python tools/build_release.py linux     # только Linux
python tools/build_release.py windows   # только Windows
```

Скрипт передаёт целевую систему каждой сборке напрямую (без синтаксиса
оболочки) и проверяет, что каждый файл — программа именно для своей системы:
`-linux` должен начинаться с `ELF`, `.exe` — с `MZ`. Запись вида
`GOOS=linux go build …` работает только в bash; в cmd и PowerShell она молча
собирает **Windows**-файл с именем `-linux`, и на Linux он не запускается
(«Exec format error») — архив `make_linux_tarball.py` такой файл теперь не
примет. Вручную то же самое:

```bash
go build -ldflags="-s -w" -o dayz-manager-web.exe ./cmd/manager
go build -ldflags="-s -w -H windowsgui" -o dayz-manager-panel.exe ./cmd/panel
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o dayz-manager-web-linux ./cmd/manager   # только в bash
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o dayz-manager-panel-linux ./cmd/panel   # только в bash
```

Всё собирается без cgo, поэтому кросс-сборка из любой ОС работает теми же
командами (для Windows — `GOOS=windows GOARCH=amd64`).

**Иконка и свойства файла.** `cmd/manager/resource_windows_amd64.syso` и
`cmd/panel/resource_windows_amd64.syso` лежат в репозитории и подхватываются
`go build` автоматически. Пересобирать их надо только если меняется иконка или
версия:

```bash
go install github.com/josephspurrier/goversioninfo/cmd/goversioninfo@latest
# после правки версии в cmd/<manager|panel>/versioninfo.json:
cd cmd/manager && goversioninfo -64 -icon=icon.ico -o resource_windows_amd64.syso versioninfo.json
cd ../panel   && goversioninfo -64 -icon=icon.ico -o resource_windows_amd64.syso versioninfo.json
```

Номер версии программы — `internal/launcher/version.go`; при выпуске меняйте
его и оба `versioninfo.json`, иначе «Свойства → Подробно» покажут старый номер.

Готовый файл полностью самодостаточен — весь веб-интерфейс встроен в бинарь
через `//go:embed`. Никакого Node.js, никаких зависимостей.

**Устройство проекта.**

```
cmd/manager/           браузерная сборка (dayz-manager-web)
cmd/panel/             приложение (dayz-manager-panel): окно и трей
internal/launcher/     общий запуск обеих сборок, версия, повторный запуск
internal/desktop/      окно WebView2 и трей (Windows), окно WebKitGTK (Linux)
internal/app/          общая часть: конфиг, сервер, RCon, Discord, серверный мод панели
internal/server/       процесс DayZServer, рестарты, вайпы, проверка модов, сообщения
internal/config/       manager.json, serverDZ.cfg с сохранением комментариев
internal/mods/         источники модов, установка, ключи, регистр букв для Linux
internal/steamcmd/     SteamCMD: вход, загрузка модов и самого сервера
internal/types/        types.xml, события, обвесы, пресеты, наборы игрока
internal/vanilla/      новинки DayZ: сравнение с файлами Bohemia
internal/validator/    проверки файлов и связей между ними, авто-исправления
internal/season/       праздники
internal/objects/      свои постройки: DayZ Editor, Expansion, init.c
internal/terrain/      карта по файлам сервера; internal/pbo/ читает архивы модов
internal/weather/      cfgweather.xml
internal/rcon/         BattlEye RCon и чат; internal/battleye/ — файлы BattlEye
internal/admlog/       админ-лог; internal/players/ — база игроков
internal/logs/         логи сервера; internal/a2s/ — запрос Steam «виден ли сервер»
internal/notify/       Discord; internal/upnp/ — порты роутера; internal/updater/ — новые версии
internal/guide/        инструкция; internal/i18n/ — тексты на 23 языках
internal/web/          HTTP-сервер, REST API, вход в панель, HTTPS
internal/web/static/   страницы панели (встраиваются при сборке)
```

Список адресов REST API — в [английской части](#rest-api).
</details>

## Помощь и идеи

Ошибка — в [Issues](https://github.com/AristarhUcolov/DayZ-Server-Manager/issues),
идея или вопрос — в
[Discussions](https://github.com/AristarhUcolov/DayZ-Server-Manager/discussions).
Половина обновления 1.3.5 выросла из таких сообщений.

## Спонсоры

Проект развивается благодаря поддержке пользователей. Список тех, кто помог, и
способы поддержать — в [SPONSORS.md](SPONSORS.md) и на странице **Спонсоры**
прямо в менеджере. Спасибо! 💙

## Лицензия

© 2026 Аристарх Уколов. Все права защищены. См. [LICENSE.md](LICENSE.md).
DayZ — товарный знак Bohemia Interactive; проект с ней не связан.

---

# English

[Русская версия ↑](#русский)

**DayZ Server Manager** is a control panel for a DayZ dedicated server in a
single file. Put it next to `DayZServer_x64.exe` and start it: the server, mods,
loot, maps, players and restarts are all set up on the screen. No Notepad, no
`.bat` files, no editing XML by hand.

- **Windows and Linux** — an app in its own window, or the panel in a browser
- **51 pages**, **23 languages**, and a beginner's guide of **23 chapters**
- **Free** for personal use

### Start in three steps

1. Download the archive for your system from the
   [latest release](https://github.com/AristarhUcolov/DayZ-Server-Manager/releases/latest):
   `dayz-manager-windows.zip` or `dayz-manager-linux.tar.gz`.
2. Unpack it into the DayZ server folder. No server yet? Use an empty folder:
   the panel downloads the server for you with SteamCMD.
3. Start the program. It asks for your language, where mods come from and who
   may open the panel, and then the "Getting started" list on the Dashboard
   takes you through the rest.

| file | what you get |
|------|--------------|
| `dayz-manager-panel.exe` / `dayz-manager-panel-linux` | **Desktop app** — the panel in its own window with a tray icon; closing the window can leave the DayZ server running |
| `dayz-manager-web.exe` / `dayz-manager-web-linux` | **Browser build** — a console and the panel in a browser tab; also fits a VPS without a desktop |

<p align="center">
  <img src="docs/img/en/dashboard.webp" alt="DayZ Server Manager dashboard" width="900">
</p>

<table>
  <tr>
    <td width="50%"><img src="docs/img/en/admin.webp" alt="Admin panel"><br>
      <b>Admin panel</b> — the running game on a map: heal, teleport, hand out items, create a car, change the weather</td>
    <td width="50%"><img src="docs/img/en/newdayz.webp" alt="New in DayZ"><br>
      <b>New in DayZ</b> — what your server lacks after the game's updates, and what the other maps have</td>
  </tr>
  <tr>
    <td><img src="docs/img/en/mods.webp" alt="Mods"><br>
      <b>Mods</b> — install, switch on and update in one click; keys and load order are taken care of</td>
    <td><img src="docs/img/en/loadout.webp" alt="Player loadout"><br>
      <b>Player loadout</b> — a character with slots: clothes, weapons with attachments, quick-bar keys</td>
  </tr>
  <tr>
    <td><img src="docs/img/en/zones.webp" alt="A map drawn from the server's files"><br>
      <b>Maps</b> — the world drawn from your own server files; zones, events and spawn points are edited right on it</td>
    <td><img src="docs/img/en/seasons.webp" alt="Holidays"><br>
      <b>Holidays</b> — New Year, Halloween and the rest start on their days and leave by themselves</td>
  </tr>
  <tr>
    <td><img src="docs/img/en/arena.webp" alt="Arena"><br>
      <b>Arena</b> — five fight modes on a circle of the map; players download nothing</td>
    <td><img src="docs/img/en/wipe.webp" alt="Wipes"><br>
      <b>Wipes</b> — at the next restart, after a warning, or by the calendar; the old world can come back</td>
  </tr>
  <tr>
    <td><img src="docs/img/en/types.webp" alt="types.xml editor"><br>
      <b>Loot</b> — types.xml as a table: search, edit in place, quick boost, undo</td>
    <td><img src="docs/img/en/attachments.webp" alt="Attachments editor"><br>
      <b>Attachments</b> — the weapon drawn with its slots, with the real spawn percentages beside them</td>
  </tr>
</table>

<details>
<summary><b>14 more pages in pictures</b></summary>
<br>
<table>
  <tr>
    <td width="50%"><img src="docs/img/en/servers.webp" alt="Servers"><br>
      <b>Servers</b> — several servers in one panel, each with its own folder, settings and ports</td>
    <td width="50%"><img src="docs/img/en/players.webp" alt="Players"><br>
      <b>Players</b> — who is online now, bans with a reason and an end date, messages to the admins, the kill feed</td>
  </tr>
  <tr>
    <td><img src="docs/img/en/vehicles.webp" alt="Vehicles"><br>
      <b>Vehicles</b> — the car with its parts in place, colours, trunk, fuel at spawn</td>
    <td><img src="docs/img/en/objects.webp" alt="Custom objects"><br>
      <b>Custom objects</b> — DayZ Editor and Expansion builds without a mod, every object on the map</td>
  </tr>
  <tr>
    <td><img src="docs/img/en/safezones.webp" alt="Safe zones"><br>
      <b>Safe zones</b> — circles where players cannot hurt each other, and protection for a fresh character</td>
    <td><img src="docs/img/en/messages.webp" alt="Server messages"><br>
      <b>Server messages</b> — a welcome, messages on a schedule, the restart countdown</td>
  </tr>
  <tr>
    <td><img src="docs/img/en/weather.webp" alt="Weather and time"><br>
      <b>Weather</b> — presets, manual control and how quickly it changes</td>
    <td><img src="docs/img/en/gameplay.webp" alt="Gameplay in pictures"><br>
      <b>Gameplay</b> — cfggameplay.json in pictures: dark nights, temperatures, stamina</td>
  </tr>
  <tr>
    <td><img src="docs/img/en/globals.webp" alt="Global variables in pictures"><br>
      <b>Globals</b> — the feel of the server in one click, infected, loot condition, timers</td>
    <td><img src="docs/img/en/server.webp" alt="Server settings in pictures"><br>
      <b>Server</b> — camera, crosshair, voice chat and the login queue in pictures</td>
  </tr>
  <tr>
    <td><img src="docs/img/en/serverupdate.webp" alt="Server update"><br>
      <b>Server update</b> — DayZ Server installed and updated with SteamCMD, your edits kept</td>
    <td><img src="docs/img/en/validator.webp" alt="Validator"><br>
      <b>Validator</b> — finds mistakes in the files and repairs what can be repaired safely</td>
  </tr>
  <tr>
    <td><img src="docs/img/en/guide.webp" alt="Beginner's guide"><br>
      <b>Guide</b> — step by step, with a picture of the page and a button that opens it</td>
    <td><img src="docs/img/en/settings.webp" alt="Manager settings"><br>
      <b>Settings</b> — access and sign-in, restarts, backups, Discord</td>
  </tr>
</table>
</details>

## Latest update — 1.3.5, “The 2027 Update”

- **Admin panel** for the game while it runs: players on the map, healing,
  teleporting, handing out items, vehicles, weather, and chat commands. Players
  download nothing.
- **New in DayZ**: what your server lacks after the game's updates, and the items
  of the other maps.
- **New drawings** all over the panel, and a Dashboard that opens with your
  server.
- **Settings are saved while the server runs** and go in at the next restart. A
  bar at the top shows what is waiting.
- **The config profile in use** stands beside the server's name and is switched
  in two clicks.
- **Wipes** without stopping the server, and by a calendar; a **restart** can be
  postponed or called off while it counts down.
- **Holidays** and **Custom objects** are two more new pages. **A welcome and
  messages from the panel**, **queue priority**, **messages to the admins** with
  `#toadmin`, **causes of death**.
- **Mods**: the page stays where it is, the automatic check works again after a
  series of crashes and says what it is doing, and a new version is downloaded
  while people play.
- **Fixed**: random crashes of the panel on Windows, `messages.xml` on Linux,
  lost weekdays in schedules, profiles and backups of another map, the reading
  of the admin log, and much more.

Every change, version by version, is in [CHANGELOG.md](CHANGELOG.md#english).

## What it does

**Server**
- Start, stop and restarts by the clock, by an interval or by memory use, with
  warnings in the game; only while the server is empty, if you like.
- Brings the server back after a crash and shows the reason: which mod, which
  error, which line of the log. After three crashes in a row it pauses instead
  of looping forever.
- Installs and updates DayZ Server itself with SteamCMD: by hand, at a restart
  or by itself. Your edits return to their files, with Bohemia's new version
  beside each to compare.
- Config profiles ("PvP weekend" and "regular PvE"), switched at a restart, on a
  schedule too.
- A wipe of everything or of the world only, once or by a calendar; world
  backups at restarts, and the old world can come back.
- Several servers in one panel.

**Mods**
- From the game client, from a folder of yours, or straight from the Steam
  Workshop through SteamCMD, with no client at all.
- Keys, load order, `-serverMod` and lowercase names for Linux are handled for
  you. A key is removed only when no other mod needs it.
- Missions, vehicles and loot that come with mods are connected from the panel;
  a separate check shows which items of a mod never made it into the economy.

**Admin panel**
- Players, vehicles, time and weather of the running game on one page: heal,
  teleport, freeze, hand out an item or a loadout, look into the inventory,
  create or repair a car, clear infected away.
- The admins you name do the same with chat commands; inside the game the page
  opens in the browser of the Steam overlay (Shift+Tab).
- It runs in the panel's server-side mod, so players download nothing, and a
  journal keeps everything that was done.

**Loot and economy**
- `types.xml` as a table, item files of your own, spawn presets, a ×2 / ×1.5 /
  ×0.5 boost with a way back to the first numbers, a "Where to find" search.
- New in DayZ: a comparison with Bohemia's current files — what the game has
  gained since your list was made, and the items of other maps; what you tick is
  added.
- Attachments, random presets and vehicles as drawings with slots, showing real
  chances instead of weights.
- Events, global variables, weather and time, `cfggameplay.json` — explained in
  plain words.

**Maps**
- The map is drawn from your server's own files: relief, water, forests, roads,
  buildings and names. Modded maps work too.
- Event points, player spawns, contaminated and safe zones, the arena and your
  own builds are edited on it. The live map shows where players are now, the
  heat map where they die.

**Players**
- A database built from the admin log: time played, name changes, kills and
  causes of death, notes and a watchlist, a leaderboard.
- Bans, the whitelist and queue priority by ID or by a link to a Steam profile;
  kicks and private messages; live chat and its searchable history.
- The arena and safe zones run in the panel's server-side mod: players download
  nothing.

**Safety**
- The Validator checks the files and the links between them; its auto-fix never
  changes what the game uses.
- A copy of every file before it is written, versions compared and brought back
  in one click, backups on a schedule, a server-health page.
- Discord: a channel for each kind of message, and a daily summary.

**Access**
- By default only this computer can open the panel. You open it to the home
  network or the internet yourself, and the internet requires a password.
- HTTPS on the same port, router port forwarding, a check whether the panel can
  be seen from outside, and a layout that fits a phone.

**Languages**: English, Русский, Deutsch, Français, Español, Italiano,
Português, Polski, Čeština, Magyar, Nederlands, Svenska, Moldovenească, Türkçe,
العربية, हिन्दी, ไทย, Tiếng Việt, Bahasa Indonesia, 中文, 繁體中文, 日本語, 한국어. A new
install opens in the language of the browser.

## Installation

**Windows.** Unpack `dayz-manager-windows.zip` into the server folder, next to
`DayZServer_x64.exe`, and start `dayz-manager-panel.exe` (the app) or
`dayz-manager-web.exe` (the browser, at `http://127.0.0.1:8787/`).

**Linux.** Unpack `dayz-manager-linux.tar.gz` into the server folder, next to
`DayZServer`. With a desktop, run this once in that folder:

```bash
chmod +x dayz-manager-panel-linux
./dayz-manager-panel-linux -install
```

The manager appears in the applications menu. Without a desktop (a VPS over
SSH):

```bash
chmod +x dayz-manager-web-linux
./dayz-manager-web-linux -no-browser -bind 0.0.0.0
```

Starting it a second time does not create a second manager, it brings up the
panel that is already open. Edit files whenever you like: DayZ reads them at the
next restart.

<details>
<summary><b>More about the app window and Linux</b></summary>

**The app window.** On Windows `dayz-manager-panel` shows the panel in an
embedded Microsoft Edge WebView2 window (already present on Windows 10/11) with
a tray icon, remembers the window's size and place, and on the first start
offers to add itself to the Start menu and the desktop (`-install` /
`-uninstall` do the same from the command line). Without WebView2 it offers
Microsoft's download and meanwhile opens in Edge/Chrome in app mode or in the
regular browser. On Linux the panel opens in its own app window built on
WebKitGTK — present on nearly every desktop (`libwebkit2gtk-4.1-0` on Debian /
Ubuntu / Mint); without it, in Chrome / Chromium / Edge / Brave in `--app` mode
or the browser. With no desktop (a VPS over SSH) the app just prints the panel
address.

**The file does not open on a double click (Linux).** Browsers save a download
without the permission to run it, and GNOME Files and many other file managers
do not start programs on a double click at all. After `-install`, start the
manager from the applications menu; `-uninstall` removes the shortcuts. Started
without a terminal, errors and the panel address are shown in a window
(zenity / kdialog) instead of being lost.

**File names (Linux).** The Linux DayZ server needs mod folder and file names in
lowercase. The manager does that itself on install and update, and marks
problems on the **Mods** page.
</details>

<details>
<summary><b>Starting with the system: systemd and a Windows service</b></summary>

**Linux.** A sample systemd unit (`/etc/systemd/system/dayz-manager.service`):

```ini
[Unit]
Description=DayZ Server Manager
After=network-online.target

[Service]
User=dayz
WorkingDirectory=/home/dayz/server
ExecStart=/home/dayz/server/dayz-manager-web-linux -no-browser -bind 0.0.0.0
# Only the manager gets SIGTERM: it shuts DayZ down cleanly itself (#shutdown)
KillMode=mixed
TimeoutStopSec=90
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload && sudo systemctl enable --now dayz-manager
```

**Windows.** The simplest way is the Startup switch in Settings → General. For a
machine nobody signs in to, run the browser build as a service with
[NSSM](https://nssm.cc/):

```bat
nssm install DayZManager "C:\DayZServer\dayz-manager-web.exe"
nssm set DayZManager AppDirectory "C:\DayZServer"
nssm set DayZManager AppParameters "-bind 0.0.0.0 -no-browser"
nssm set DayZManager Start SERVICE_AUTO_START
nssm start DayZManager
```

The panel is at `http://<server>:8787/` right after Windows boots. Before
opening it beyond this machine, turn on the panel login and run the
remote-access checks: Settings → Access & security.
</details>

<details>
<summary><b>Command-line flags</b></summary>

| flag           | default          | meaning                                             |
|----------------|------------------|-----------------------------------------------------|
| `-port`        | `8787`           | Panel port. If another program holds it, the next free port is used. |
| `-bind`        | *(from settings)* | Bind address. Blank = follows exposure: `127.0.0.1` for Local, `0.0.0.0` for LAN. |
| `-no-browser`  | `false`          | `dayz-manager-web` only: don't auto-open the browser on start. |
| `-reset-login` | `false`          | Turn the panel login off (forgotten password), then start as usual. |
| `-set-login NAME` | —             | Turn the panel login on for this user (asks for the password in the terminal), then start — for a server without a desktop. |
| `-exposure MODE` | —              | Save the panel exposure before starting: `local`, `lan` or `internet` (`internet` needs a login). |
| `-install`     | —                | Linux: add the manager to the applications menu and the desktop, then exit (`-uninstall` removes it). |
| `-autostart`   | `false`          | Started together with the computer: no browser, the app stays in the tray. Set by Settings → General → Startup. |
| `-dir FOLDER`  | *(working or program folder)* | The DayZ server folder when the manager lives elsewhere. |
| `-version`     | —                | Print version and exit.                             |
</details>

## Building from source

Ready files are in the releases; building them yourself is optional. It takes
Go 1.23+; the version the releases are built with is fetched by the `go` command
itself.

```bash
go build -o dayz-manager-web.exe ./cmd/manager
go build -o dayz-manager-panel.exe ./cmd/panel
```

<details>
<summary><b>Release builds, the icon, the REST API</b></summary>

**Release builds.** `-s -w` drop the symbol table and DWARF debug info — about
3.4 MB that is never read at runtime. They do not affect behaviour or panic
tracebacks (Go takes function names and line numbers from `pclntab`, which
these flags leave alone), so a crash report from a user is just as detailed.
**The binaries on GitHub Releases are built this way.** `-H windowsgui` keeps
the desktop app from opening a console window:

```bash
python tools/build_release.py           # all four + dayz-manager-linux.tar.gz + dayz-manager-windows.zip
python tools/build_release.py linux     # Linux only
python tools/build_release.py windows   # Windows only
```

The script hands each build its target system directly (no shell syntax) and
checks that every file really is a program for that system: a `-linux` file
must start with `ELF`, an `.exe` with `MZ`. `GOOS=linux go build …` only works
in bash — in cmd and PowerShell it silently builds a **Windows** file under the
`-linux` name, which Linux refuses ("Exec format error"); `make_linux_tarball.py`
no longer packs such a file. By hand:

```bash
go build -ldflags="-s -w" -o dayz-manager-web.exe ./cmd/manager
go build -ldflags="-s -w -H windowsgui" -o dayz-manager-panel.exe ./cmd/panel
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o dayz-manager-web-linux ./cmd/manager   # bash only
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o dayz-manager-panel-linux ./cmd/panel   # bash only
```

Nothing needs cgo, so cross-compiling from any OS works with the same commands
(`GOOS=windows GOARCH=amd64` for Windows).

**Icon and file properties.** `cmd/manager/resource_windows_amd64.syso` and
`cmd/panel/resource_windows_amd64.syso` are committed and `go build` links them
automatically. Regenerate them only when the icon or the version changes:

```bash
go install github.com/josephspurrier/goversioninfo/cmd/goversioninfo@latest
# after editing the version in cmd/<manager|panel>/versioninfo.json:
cd cmd/manager && goversioninfo -64 -icon=icon.ico -o resource_windows_amd64.syso versioninfo.json
cd ../panel   && goversioninfo -64 -icon=icon.ico -o resource_windows_amd64.syso versioninfo.json
```

The program version lives in `internal/launcher/version.go`; bump it and both
`versioninfo.json` files on release, or Properties → Details will show the old
number.

The resulting binary is fully self-contained — the web UI is embedded via
`//go:embed`. No Node.js, no runtime deps.

#### REST API

The pages use the same addresses, so anything the panel does can be scripted.

- `GET  /api/info` · `GET /api/i18n` · `GET /api/guide` · `GET /api/changelog`
- `GET  /api/config` · `POST /api/config` — the manager's settings
- `GET  /api/server/status` · `POST /api/server/{start|stop|restart}`
- `POST /api/server/restart-countdown` — restart after the usual warnings
- `POST /api/server/restart-order` — postpone or call off a restart that counts down
- `GET  /api/pending-restart` · `POST /api/staged/cancel` — what waits for the next restart
- `GET  /api/servercfg` · `POST /api/servercfg` · `POST /api/servercfg/mission`
- `GET  /api/mods` · `GET /api/mods/auto` · `POST /api/mods/auto/check`
- `POST /api/mods/{install|uninstall|update|update-all|sync-all|sync-keys|enable|order}`
- `GET  /api/types?file=…` · `GET /api/types/item` · `POST /api/types/bulk-patch`
- `GET  /api/types/presets` · `POST /api/types/apply-preset`
- `GET  /api/events` · `GET /api/moded` · `POST /api/moded/{create|delete}`
- `GET  /api/newdayz` · `POST /api/newdayz/{list|abroad|add}` — what the game has gained
- `GET  /api/vehicles` · `POST /api/vehicles/parts`
- `GET  /api/validate` · `POST /api/validate/fix`
- `GET  /api/rcon/players` · `POST /api/rcon/{say|kick|ban|command}`
- `GET  /api/rcon/chat/recent` · `GET /api/chat/{days|archive|search|export}`
- `GET  /api/players` · `GET /api/players/reports` · `GET /api/{bans|whitelist|priority}`
- `GET  /api/weather` · `POST /api/weather/{preset|custom|time}`
- `GET  /api/seasons` · `GET /api/objects` · `GET /api/arena` · `GET /api/safezones`
- `GET  /api/admin/{live|log}` · `POST /api/admin/{cmd|inventory|save}` — the admin panel
- `GET  /api/wipe/{preview|list}` · `POST /api/wipe` · `POST /api/wipe/{restore|delete}`
- `GET  /api/config-profiles` · `POST /api/config-profiles/{save|apply|delete|revert}`
- `GET  /api/logs/{list|read|stream}` · `GET /api/admlog/recent`
- `GET  /api/backup/export` · `POST /api/backup/import` · `GET /api/world-backups`
- `GET  /api/files/{tree|read}?path=…` · `POST /api/files/write`
- `GET  /api/missions/{full|available|linked}` · `POST /api/missions/{install|import|activate|delete}`
- `GET  /api/map/{layers|layer.png|buildings|zones|objects|live|heat}`
- `GET  /api/auth/status` · `POST /api/auth/{login|logout|setup|change|disable|trust|revoke}`
- `GET  /api/remote/status` · `POST /api/remote/{upnp|check|firewall}`

With the panel login on, every address except `info`, `i18n` and
`auth/{status,login,logout}` needs a session cookie, and requests from other
websites are refused.

Files can be written while the DayZ server runs; they apply at its next restart.
The answer is `409 Conflict` when "Settings while the server runs" is set to
lock the pages, and for the few things that need a stopped server: importing
files, BattlEye's own files, restoring a whole backup or an old world.
</details>

## Help and ideas

A bug goes to [Issues](https://github.com/AristarhUcolov/DayZ-Server-Manager/issues),
an idea or a question to
[Discussions](https://github.com/AristarhUcolov/DayZ-Server-Manager/discussions).
Half of the 1.3.5 update grew out of such messages.

## Sponsors

The project grows thanks to its supporters. The people who chipped in, and the
ways to help, are in [SPONSORS.md](SPONSORS.md) and on the **Sponsors** page
inside the manager. Thank you! 💙

## License

Copyright © 2026 Aristarh Ucolov. All rights reserved. See
[LICENSE.md](LICENSE.md). DayZ is a trademark of Bohemia Interactive; this
project is not affiliated with it.

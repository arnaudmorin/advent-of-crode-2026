// costard: OpenStack in a suit.
// An elegant OpenStack TUI served like a fine restaurant by a very formal maître d'hôtel:
// La Carte (flavors), La Cave (images), La Salle (servers of every region), and l'addition.
package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ---------------------------------------------------------------- palette & typography

var (
	bgHex     = "#1c1b19"
	ivoryHex  = "#f3ecdc"
	goldHex   = "#c9a227"
	greyHex   = "#8a8577"
	wineHex   = "#9b2335"
	sageHex   = "#8fa88a"
	smallCaps = map[rune]rune{'A': 'ᴀ', 'B': 'ʙ', 'C': 'ᴄ', 'D': 'ᴅ', 'E': 'ᴇ', 'F': 'ꜰ', 'G': 'ɢ', 'H': 'ʜ', 'I': 'ɪ', 'J': 'ᴊ', 'K': 'ᴋ', 'L': 'ʟ', 'M': 'ᴍ', 'N': 'ɴ', 'O': 'ᴏ', 'P': 'ᴘ', 'Q': 'ǫ', 'R': 'ʀ', 'S': 'ꜱ', 'T': 'ᴛ', 'U': 'ᴜ', 'V': 'ᴠ', 'W': 'ᴡ', 'X': 'x', 'Y': 'ʏ', 'Z': 'ᴢ', 'É': 'ᴇ', 'È': 'ᴇ', 'À': 'ᴀ', 'Ç': 'ᴄ'}
)

// caps renders "La Carte" as "Lᴀ Cᴀʀᴛᴇ".
func caps(s string) string {
	var b strings.Builder
	for _, w := range strings.Split(s, " ") {
		if b.Len() > 0 {
			b.WriteString("  ")
		}
		for i, r := range []rune(strings.ToUpper(w)) {
			if i > 0 {
				if sc, ok := smallCaps[r]; ok {
					r = sc
				}
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

func hex(h string) (float64, float64, float64) {
	v, _ := strconv.ParseUint(strings.TrimPrefix(h, "#"), 16, 32)
	return float64(v >> 16 & 255), float64(v >> 8 & 255), float64(v & 255)
}

// blend fades a color in from the background: the slow fades between screens.
func blend(h string, t float64) lipgloss.Color {
	r1, g1, b1 := hex(bgHex)
	r2, g2, b2 := hex(h)
	t = math.Max(0, math.Min(1, t))
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", int(r1+(r2-r1)*t), int(g1+(g2-g1)*t), int(b1+(b2-b1)*t)))
}

// ---------------------------------------------------------------- model

const (
	scrAccueil = iota
	scrCarte
	scrCave
	scrSalle
	scrOrderImage
	scrOrderName
	scrAddition
)

type (
	flavorsMsg struct {
		region string
		list   []Flavor
		err    error
	}
	imagesMsg struct {
		region string
		list   []Image
		err    error
	}
	serversMsg struct {
		list []Server
		errs map[string]error
	}
	createdMsg struct {
		id, name string
		err      error
	}
	fadeMsg struct{}
)

type model struct {
	cloud         *Cloud
	service       bool
	key, net      string
	region        int
	screen        int
	fade          float64
	cursor        map[int]int
	flavors       map[string][]Flavor
	images        map[string][]Image
	errs          map[string]error
	servers       []Server
	serverErrs    map[string]error
	serversLoaded bool
	order         struct {
		flavor Flavor
		image  Image
		name   string
	}
	remark string
	w, h   int
	busy   bool
}

func (m *model) reg() string { return m.cloud.Regions[m.region] }

func fadeTick() tea.Cmd {
	return tea.Tick(30*time.Millisecond, func(time.Time) tea.Msg { return fadeMsg{} })
}

func (m *model) goTo(s int) tea.Cmd {
	m.screen, m.fade = s, 0
	cmds := []tea.Cmd{fadeTick()}
	switch s {
	case scrCarte:
		m.remark = pick("Notre carte de ce soir, Monsieur. Tout est fait maison, dans nos datacenters.",
			"Puis-je recommander le d2-4 ? Un classique, léger, idéal pour un déjeuner d'affaires.")
		cmds = append(cmds, m.loadFlavors())
	case scrCave, scrOrderImage:
		m.remark = pick("Notre cave, Monsieur. Nous avons quelques millésimes remarquables.",
			"Je me permets de déconseiller l'Ubuntu 18.04. Il a mal vieilli.")
		cmds = append(cmds, m.loadImages())
	case scrSalle:
		m.remark = "Voici la salle, Monsieur. Toutes nos maisons, réunies en une seule."
		if !m.serversLoaded {
			cmds = append(cmds, m.loadServers())
		}
	case scrOrderName:
		m.remark = "À quel nom dois-je inscrire la réservation, Monsieur ?"
	case scrAddition:
		m.remark = "Votre addition, Monsieur. Prenez tout votre temps."
	case scrAccueil:
		m.remark = "Bonsoir Monsieur. Avez-vous réservé ?"
	}
	return tea.Batch(cmds...)
}

func pick(s ...string) string { return s[rand.Intn(len(s))] }

func (m *model) loadFlavors() tea.Cmd {
	r := m.reg()
	if _, ok := m.flavors[r]; ok {
		return nil
	}
	return func() tea.Msg {
		l, err := m.cloud.Flavors(context.Background(), r)
		return flavorsMsg{r, l, err}
	}
}

func (m *model) loadImages() tea.Cmd {
	r := m.reg()
	if _, ok := m.images[r]; ok {
		return nil
	}
	return func() tea.Msg {
		l, err := m.cloud.Images(context.Background(), r)
		return imagesMsg{r, l, err}
	}
}

func (m *model) loadServers() tea.Cmd {
	m.busy = true
	return func() tea.Msg {
		l, errs := m.cloud.AllServers(context.Background())
		return serversMsg{l, errs}
	}
}

func (m *model) Init() tea.Cmd { return m.goTo(scrAccueil) }

func (m *model) list() int {
	switch m.screen {
	case scrCarte:
		return len(m.flavors[m.reg()])
	case scrCave, scrOrderImage:
		return len(m.images[m.reg()])
	case scrSalle:
		return len(m.servers)
	}
	return 0
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case fadeMsg:
		if m.fade < 1 {
			m.fade += 0.08
			return m, fadeTick()
		}
	case flavorsMsg:
		sort.SliceStable(msg.list, func(i, j int) bool { return price(msg.list[i]) < price(msg.list[j]) })
		sort.SliceStable(msg.list, func(i, j int) bool { return courseRank(msg.list[i]) < courseRank(msg.list[j]) })
		m.flavors[msg.region], m.errs["f"+msg.region] = msg.list, msg.err
	case imagesMsg:
		m.images[msg.region], m.errs["i"+msg.region] = msg.list, msg.err
	case serversMsg:
		m.servers, m.serverErrs, m.serversLoaded, m.busy = msg.list, msg.errs, true, false
	case createdMsg:
		m.busy = false
		if msg.err != nil {
			m.remark = "Je suis confus, Monsieur… la cuisine refuse : " + msg.err.Error()
		} else {
			m.serversLoaded = false
			cmd := m.goTo(scrSalle)
			m.remark = fmt.Sprintf("C'est fait, Monsieur. La table « %s » vous attend. Bon appétit.", msg.name)
			return m, cmd
		}
	case tea.KeyMsg:
		if m.screen == scrOrderName {
			switch msg.Type {
			case tea.KeyEnter:
				if strings.TrimSpace(m.order.name) != "" {
					return m, m.goTo(scrAddition)
				}
			case tea.KeyEsc:
				return m, m.goTo(scrCarte)
			case tea.KeyBackspace:
				if r := []rune(m.order.name); len(r) > 0 {
					m.order.name = string(r[:len(r)-1])
				}
			case tea.KeyRunes, tea.KeySpace:
				m.order.name += strings.ReplaceAll(string(msg.Runes), " ", "-")
			case tea.KeyCtrlC:
				return m, tea.Quit
			}
			return m, nil
		}
		k := msg.String()
		switch k {
		case "ctrl+c", "q":
			if m.screen == scrAccueil || k == "ctrl+c" {
				return m, tea.Quit
			}
			return m, m.goTo(scrAccueil)
		case "1":
			return m, m.goTo(scrCarte)
		case "2":
			return m, m.goTo(scrCave)
		case "3":
			return m, m.goTo(scrSalle)
		case "tab", "right", "l":
			if m.screen <= scrSalle {
				return m, m.goTo(m.screen%3 + 1)
			}
		case "shift+tab", "left", "h":
			if m.screen <= scrSalle {
				return m, m.goTo((m.screen+1)%3 + 1)
			}
		case "r":
			if m.screen == scrSalle {
				return m, m.loadServers()
			}
			m.region = (m.region + 1) % len(m.cloud.Regions)
			m.remark = "Nous changeons de maison : bienvenue à " + m.reg() + ", Monsieur."
			m.fade = 0
			return m, tea.Batch(fadeTick(), m.loadFlavors(), m.loadImages())
		case "up", "k":
			m.cursor[m.screen] = max(0, m.cursor[m.screen]-1)
		case "down", "j":
			m.cursor[m.screen] = min(max(0, m.list()-1), m.cursor[m.screen]+1)
		case "esc":
			if m.screen == scrOrderImage || m.screen == scrAddition {
				m.remark = "Très bien, Monsieur. Nous oublions cette commande."
				return m, m.goTo(scrCarte)
			}
			return m, m.goTo(scrAccueil)
		case "enter", "c":
			switch m.screen {
			case scrAccueil:
				return m, m.goTo(scrCarte)
			case scrCarte:
				fl := m.flavors[m.reg()]
				if len(fl) == 0 {
					return m, nil
				}
				if !m.service {
					m.remark = "Je suis navré, Monsieur : la maison ne prend pas de commandes ce soir (relancez sans --service=false)."
					return m, nil
				}
				m.order.flavor = fl[m.cursor[scrCarte]]
				cmd := m.goTo(scrOrderImage)
				m.remark = "Et pour accompagner votre " + m.order.flavor.Name + ", quel millésime ?"
				return m, cmd
			case scrOrderImage:
				im := m.images[m.reg()]
				if len(im) == 0 {
					return m, nil
				}
				m.order.image = im[m.cursor[scrOrderImage]]
				m.order.name = FrenchName(rand.New(rand.NewSource(time.Now().UnixNano())))
				return m, m.goTo(scrOrderName)
			case scrAddition:
				if m.busy {
					return m, nil
				}
				m.busy = true
				m.remark = "Je transmets en cuisine…"
				o, reg := m.order, m.reg()
				return m, func() tea.Msg {
					ctx := context.Background()
					nets, err := m.cloud.Networks(ctx, reg)
					if err != nil {
						return createdMsg{err: err}
					}
					n, err := PickNetwork(nets, m.net)
					if err != nil {
						return createdMsg{err: err}
					}
					id, err := m.cloud.Create(ctx, CreateReq{Region: reg, Name: o.name, FlavorID: o.flavor.ID, ImageID: o.image.ID,
						NetworkID: n.ID, KeyName: m.key, Metadata: map[string]string{"served-by": "costard"}})
					return createdMsg{id, o.name, err}
				}
			}
		}
	}
	return m, nil
}

// ---------------------------------------------------------------- the menu, the wine list, the room

func price(f Flavor) float64 {
	return float64(f.VCPUs)*6.5 + float64(f.RAM)/1024*2.2 + float64(f.Disk)*0.04
}

func courseRank(f Flavor) int {
	return map[string]int{"Les Entrées": 0, "Les Plats": 1, "Les Pièces du Boucher": 2, "Le Festin du Chef": 3}[course(f)]
}

func course(f Flavor) string {
	switch {
	case f.VCPUs <= 2:
		return "Les Entrées"
	case f.VCPUs <= 8:
		return "Les Plats"
	case f.VCPUs <= 32:
		return "Les Pièces du Boucher"
	}
	return "Le Festin du Chef"
}

func garnish(f Flavor) string {
	if f.Disk > 0 {
		return fmt.Sprintf("servi avec son disque de %d Go", f.Disk)
	}
	return "servi sans disque, sur un lit de volumes Cinder"
}

func tasting(img Image) (string, string) {
	n := strings.ToLower(img.Name)
	notes := "robe neutre, finale sans surprise"
	switch {
	case strings.Contains(n, "debian"):
		notes = "robe stable, notes de .deb, longue garde"
	case strings.Contains(n, "ubuntu"):
		notes = "fruité, bouquet de snaps, se boit jeune"
	case strings.Contains(n, "alpine"):
		notes = "léger, minéral, d'une sobriété remarquable"
	case strings.Contains(n, "windows"):
		notes = "capiteux, tanins de licence prononcés"
	case strings.Contains(n, "rocky"), strings.Contains(n, "centos"), strings.Contains(n, "alma"):
		notes = "charpenté, d'une grande fidélité au cépage RHEL"
	case strings.Contains(n, "fedora"):
		notes = "vif, primeur, à consommer dans l'année"
	}
	if t, _ := img.Properties["image_type"].(string); t == "snapshot" {
		notes = "cuvée privée, mise en bouteille au domaine"
	}
	garde := "à boire maintenant"
	switch age := time.Since(img.Created); {
	case age > 5*365*24*time.Hour:
		garde = "à boire rapidement… ou pas du tout"
	case age > 2*365*24*time.Hour:
		garde = "à son apogée"
	case age < 90*24*time.Hour:
		garde = "un peu jeune, à laisser reposer"
	}
	return notes, garde
}

func politely(s Server) (string, string) {
	switch s.Status {
	case "ACTIVE":
		return "Le client est servi.", sageHex
	case "SHUTOFF":
		return "La table est dressée, le client est sorti fumer.", greyHex
	case "ERROR":
		return fmt.Sprintf("La table « %s » est souffrante, Monsieur.", s.Name), wineHex
	case "BUILD":
		return "En cuisine, Monsieur. Encore un instant.", goldHex
	case "REBOOT", "HARD_REBOOT":
		return "Nous changeons les couverts.", goldHex
	case "PAUSED", "SUSPENDED":
		return "Le client fait une pause digestive.", greyHex
	}
	return "Situation… inhabituelle, Monsieur (" + s.Status + ").", greyHex
}

// leader fills with dots between a left and a right part, menu style.
func leader(left, right string, w int) string {
	n := w - lipgloss.Width(left) - lipgloss.Width(right) - 2
	if n < 1 {
		n = 1
	}
	return left + " " + strings.Repeat("·", n) + " " + right
}

// window keeps the cursor visible in a long list.
func window(n, cur, h int) (int, int) {
	if n <= h {
		return 0, n
	}
	from := max(0, min(cur-h/2, n-h))
	return from, from + h
}

func (m *model) View() string {
	if m.w == 0 {
		return ""
	}
	f := m.fade
	st := func(h string) lipgloss.Style {
		return lipgloss.NewStyle().Foreground(blend(h, f)).Background(lipgloss.Color(bgHex))
	}
	ivory, gold, grey := st(ivoryHex), st(goldHex), st(greyHex)
	cw := min(84, m.w-6)
	var b []string
	line := func(s string) { b = append(b, s) }
	center := func(s string) string {
		return lipgloss.PlaceHorizontal(cw, lipgloss.Center, s, lipgloss.WithWhitespaceBackground(lipgloss.Color(bgHex)))
	}

	// header: the house and its tabs
	line(center(gold.Bold(true).Render("✦  C O S T A R D  ✦")))
	line(center(grey.Italic(true).Render("Maison fondée en 2010 · " + caps("Cuisine OpenStack") + " · " + m.reg())))
	tabs := []string{"La Carte", "La Cave", "La Salle"}
	var tb []string
	for i, tname := range tabs {
		s := grey
		if m.screen == i+1 || (m.screen == scrOrderImage && i == 1) {
			s = gold.Underline(true)
		}
		tb = append(tb, s.Render(fmt.Sprintf("%d  %s", i+1, caps(tname))))
	}
	line(center(strings.Join(tb, grey.Render("     "))))
	line(gold.Render(strings.Repeat("─", cw)))
	line("")
	headN := len(b)
	bodyH := m.h - 6 - headN
	selLine := -1

	switch m.screen {
	case scrAccueil:
		for i := 0; i < bodyH/2-4; i++ {
			line("")
		}
		line(center(ivory.Italic(true).Render("« Bonsoir Monsieur, et bienvenue. »")))
		line("")
		line(center(grey.Render(fmt.Sprintf("Nous disposons de %d maisons ce soir : %s", len(m.cloud.Regions), strings.Join(m.cloud.Regions, ", ")))))
		line("")
		line(center(gold.Render("Entrée  ·  voir la carte")))
		if m.cloud.Mock {
			line("")
			line(center(grey.Italic(true).Render("(ce soir, le restaurant est une maquette : --mock)")))
		}
	case scrCarte:
		fl := m.flavors[m.reg()]
		if err := m.errs["f"+m.reg()]; err != nil {
			line(center(st(wineHex).Render("La cuisine est fermée : " + err.Error())))
		} else if fl == nil {
			line(center(grey.Italic(true).Render("Le chef rédige la carte…")))
		}
		last := ""
		for i := 0; i < len(fl); i++ {
			fv := fl[i]
			if c := course(fv); c != last {
				if last != "" {
					line("")
				}
				line(center(gold.Italic(true).Render("— " + c + " —")))
				last = c
			}
			s, mark := ivory, "  "
			if i == m.cursor[scrCarte] {
				s, mark = gold.Bold(true), "❯ "
				selLine = len(b)
			}
			line(s.Render(leader(mark+fv.Name, fmt.Sprintf("%.2f €", price(fv)), cw)))
			line(grey.Italic(true).Render(fmt.Sprintf("    %d vCPU, %d Go — %s", fv.VCPUs, fv.RAM/1024, garnish(fv))))
		}
		line("")
		line(center(grey.Italic(true).Render("prix indicatifs, par mois, service non compris")))
	case scrCave, scrOrderImage:
		im := m.images[m.reg()]
		if err := m.errs["i"+m.reg()]; err != nil {
			line(center(st(wineHex).Render("La cave est fermée : " + err.Error())))
		} else if im == nil {
			line(center(grey.Italic(true).Render("Le sommelier descend à la cave…")))
		}
		if m.screen == scrOrderImage {
			line(center(ivory.Italic(true).Render("Pour accompagner votre " + m.order.flavor.Name + " :")))
			line("")
		}
		for i := 0; i < len(im); i++ {
			img := im[i]
			notes, garde := tasting(img)
			s, mark := ivory, "  "
			if i == m.cursor[m.screen] {
				s, mark = st(wineHex).Bold(true), "❯ "
				selLine = len(b)
			}
			line(s.Render(leader(mark+img.Name, fmt.Sprintf("millésime %d", img.Created.Year()), cw)))
			line(grey.Italic(true).Render("    " + notes))
			line(grey.Render("    " + garde))
		}
	case scrSalle:
		if !m.serversLoaded {
			line(center(grey.Italic(true).Render("Le maître d'hôtel fait le tour des maisons…")))
			break
		}
		var rows []string
		lastR := ""
		for i, s := range m.servers {
			if s.Region != lastR {
				rows = append(rows, gold.Italic(true).Render("— Salle "+s.Region+" —"))
				lastR = s.Region
			}
			mark, ns := "  ", ivory
			if i == m.cursor[scrSalle] {
				mark, ns = "❯ ", gold.Bold(true)
			}
			say, col := politely(s)
			ip := strings.Join(s.IPs, " ")
			rows = append(rows, ns.Render(leader(mark+"Table "+s.Name, s.FlavorName+"  "+ip, cw)))
			rows = append(rows, st(col).Italic(true).Render("    "+say))
		}
		var regs []string
		for r := range m.serverErrs {
			regs = append(regs, r)
		}
		sort.Strings(regs)
		for _, r := range regs {
			rows = append(rows, st(wineHex).Italic(true).Render(fmt.Sprintf("La maison %s ne répond pas ce soir, Monsieur.", r)))
		}
		for i, r := range rows {
			if strings.Contains(r, "❯") {
				selLine = len(b) + i
			}
		}
		b = append(b, rows...)
	case scrOrderName:
		for i := 0; i < bodyH/2-3; i++ {
			line("")
		}
		line(center(ivory.Italic(true).Render("Au nom de :")))
		line("")
		line(center(gold.Bold(true).Render(m.order.name + "▏")))
		line("")
		line(center(grey.Render("Entrée pour valider · Échap pour renoncer")))
	case scrAddition:
		o := m.order
		rw := 46
		rcpt := []string{
			center(gold.Render("✦  L'ADDITION  ✦")),
			center(grey.Render("Table « " + o.name + " » · maison " + m.reg())),
			"",
			center(ivory.Render(leader(o.flavor.Name, fmt.Sprintf("%.2f €", price(o.flavor)), rw))),
			center(grey.Italic(true).Render(fmt.Sprintf("%d vCPU · %d Go de RAM · %d Go de disque", o.flavor.VCPUs, o.flavor.RAM/1024, o.flavor.Disk))),
			center(ivory.Render(leader(o.image.Name, "offert", rw))),
			center(ivory.Render(leader("Réseau, eau plate", "offert", rw))),
			center(ivory.Render(leader("Service", "non compris", rw))),
			center(gold.Render(strings.Repeat("─", rw))),
			center(gold.Bold(true).Render(leader("TOTAL indicatif / mois", fmt.Sprintf("%.2f €", price(o.flavor)), rw))),
			"",
			center(grey.Render("Entrée : régler l'addition (créer le serveur) · Échap : renoncer")),
		}
		for i := 0; i < bodyH/2-len(rcpt)/2; i++ {
			line("")
		}
		b = append(b, rcpt...)
	}

	// keep the selected line visible when the body is too long
	if body := b[headN:]; len(body) > bodyH && bodyH > 0 {
		sel := max(0, selLine-headN)
		from, to := window(len(body), sel, bodyH)
		b = append(b[:headN:headN], body[from:to]...)
	}
	body := lipgloss.JoinVertical(lipgloss.Left, b...)
	body = lipgloss.NewStyle().Height(m.h - 6).Width(cw).Background(lipgloss.Color(bgHex)).Render(body)
	foot := gold.Render(strings.Repeat("─", cw)) + "\n" +
		lipgloss.NewStyle().Width(cw).Foreground(blend(ivoryHex, f)).Background(lipgloss.Color(bgHex)).Italic(true).Render("🎩  "+m.remark) + "\n" +
		grey.Render(leader("1·2·3 rubriques · ↑/↓ choisir · Entrée commander", "r maison suivante · q partir", cw))
	page := lipgloss.JoinVertical(lipgloss.Left, body, foot)
	return lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Top, page,
		lipgloss.WithWhitespaceBackground(lipgloss.Color(bgHex)))
}

func main() {
	mock := flag.Bool("mock", false, "use a fake cloud")
	service := flag.Bool("service", true, "the house takes orders: allow creating servers (--service=false to only look)")
	key := flag.String("key", "", "keypair to give to new servers")
	network := flag.String("network", "", "network for new servers (default: Ext-Net, public, or the first one)")
	flag.Parse()
	cloud, err := NewCloud(context.Background(), *mock)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	m := &model{cloud: cloud, service: *service, key: *key, net: *network, cursor: map[int]int{},
		flavors: map[string][]Flavor{}, images: map[string][]Image{}, errs: map[string]error{}}
	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Au revoir, Monsieur. Au plaisir de vous revoir. 🎩")
}

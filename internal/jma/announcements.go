package jma

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var japanesePrefectures = strings.Fields("北海道 青森県 岩手県 宮城県 秋田県 山形県 福島県 茨城県 栃木県 群馬県 埼玉県 千葉県 東京都 神奈川県 新潟県 富山県 石川県 福井県 山梨県 長野県 岐阜県 静岡県 愛知県 三重県 滋賀県 京都府 大阪府 兵庫県 奈良県 和歌山県 鳥取県 島根県 岡山県 広島県 山口県 徳島県 香川県 愛媛県 高知県 福岡県 佐賀県 長崎県 熊本県 大分県 宮崎県 鹿児島県 沖縄県")

type Announcement struct {
	Earthquake  *Earthquake `json:"earthquake,omitempty"`
	Kind        string      `json:"kind,omitempty"`
	Downgraded  bool        `json:"downgraded,omitempty"`
	Typhoon     *Typhoon    `json:"typhoon,omitempty"`
	ID          string      `json:"id"`
	ISO         string      `json:"iso"`
	Name        string      `json:"name"`
	Time        time.Time   `json:"time"`
	Explanation string      `json:"explanation"`
	Warnings    []string    `json:"warnings"`
	Severity    int         `json:"severity"`
	Speech      string      `json:"speech"`
	Expires     time.Time   `json:"expires"`
	Bounds      [4]float64  `json:"bounds"`
	Areas       []string    `json:"areas,omitempty"`
}

func MakeAnnouncement(r Report, p Prefecture) Announcement {
	name := p.Name
	n, _ := strconv.Atoi(strings.TrimPrefix(p.ISO, "JP-"))
	if n > 0 && n <= 47 {
		name = japanesePrefectures[n-1]
	}
	names := map[string]bool{}
	areaSet := map[string]bool{}
	for _, a := range r.Alerts {
		if a.ISO == p.ISO {
			names[a.Name] = true
			if a.Area != "" {
				areaSet[a.Area] = true
			}
		}
	}
	warnings := []string{}
	for name := range names {
		warnings = append(warnings, name)
	}
	sort.Strings(warnings)
	areas := []string{}
	for area := range areaSet {
		areas = append(areas, area)
	}
	sort.Strings(areas)
	if r.Cancelled {
		warnings = []string{"発表情報の取消"}
	} else if len(warnings) == 0 {
		warnings = []string{"警報・注意報の解除"}
	}
	explanation := strings.TrimSpace(r.Headline)
	if explanation == "" {
		explanation = "この電文には解説文がありません。"
	}
	level := warningLevelSpeech(p.Severity)
	speech := fmt.Sprintf("%s、気象警報・注意報。%s。%s。\n%s。\n%s", name, r.Time.In(time.FixedZone("JST", 9*3600)).Format("2006年1月2日 15:04"), level, strings.Join(warnings, "、"), explanation)
	if r.IsTornado() {
		valid := ""
		if !r.ValidUntil.IsZero() {
			valid = "この情報は" + r.ValidUntil.In(time.FixedZone("JST", 9*3600)).Format("2日15:04") + "まで有効です。"
			explanation = strings.TrimSpace(explanation + "\n" + valid)
		}
		speech = strings.TrimSpace(name + "、" + level + "。竜巻注意情報\n" + r.Headline + "\n" + valid)
	}
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(r.Key+r.Time.String()+r.Issued.String()+p.ISO)))
	down := false
	for _, iso := range r.Downgraded {
		if iso == p.ISO {
			down = true
		}
	}
	kind := ""
	if r.IsTornado() {
		kind = "tornado"
	}
	return Announcement{Kind: kind, ID: id, ISO: p.ISO, Name: name, Time: r.Time, Explanation: explanation, Warnings: warnings, Severity: p.Severity, Speech: speech, Bounds: p.Bounds, Areas: areas, Downgraded: down}
}

// Keep the displayed warning category and its weather text in one speech item.
// These display categories are not evacuation instructions.
func warningLevelSpeech(severity int) string {
	switch severity {
	case 1:
		return "警報レベル2、注意報"
	case 2:
		return "警報レベル3、警報"
	case 3:
		return "警報レベル4、危険警報"
	case 4:
		return "警報レベル5、特別警報"
	default:
		return "警報・注意報なし"
	}
}

// Bouyomi's TCP Talk packet: little-endian command, speed, tone, volume,
// voice (five int16s), UTF-8 encoding byte, uint32 byte length, then text.
func SpeechPacket(text string) []byte {
	b := []byte(text)
	out := make([]byte, 15+len(b))
	binary.LittleEndian.PutUint16(out, 1)
	for _, i := range []int{2, 4, 6} {
		binary.LittleEndian.PutUint16(out[i:], 65535)
	}
	binary.LittleEndian.PutUint32(out[11:], uint32(len(b)))
	copy(out[15:], b)
	return out
}
func Speak(ctx context.Context, address, text string) error {
	return sendPacket(ctx, address, SpeechPacket(text))
}

func SpeakAdjusted(ctx context.Context, address, text string, rate, pitch, volume float64, voice int) error {
	packet := SpeechPacket(text)
	for index, value := range []float64{rate, pitch, volume} {
		binary.LittleEndian.PutUint16(packet[2+index*2:], uint16(value*100+0.5))
	}
	binary.LittleEndian.PutUint16(packet[8:], uint16(voice))
	return sendPacket(ctx, address, packet)
}

func sendPacket(ctx context.Context, address string, b []byte) error {
	d := net.Dialer{Timeout: 2 * time.Second}
	c, e := d.DialContext(ctx, "tcp", address)
	if e != nil {
		return e
	}
	defer c.Close()
	c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	for len(b) > 0 {
		n, e := c.Write(b)
		if e != nil {
			return e
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}

type AnnouncementState struct {
	Active     *Announcement `json:"active"`
	Pending    int           `json:"pending"`
	TTSEnabled bool          `json:"ttsEnabled"`
	TTSError   string        `json:"ttsError"`
}
type Announcer struct {
	mu          sync.Mutex
	queue       []Announcement
	active      *Announcement
	wake        chan struct{}
	interrupt   chan struct{}
	ttsError    string
	Address     string
	Duration    time.Duration
	Send        func(context.Context, string, string) error
	BeforeSpeak func(context.Context, Announcement) error
}

func NewAnnouncer(address string) *Announcer {
	return &Announcer{Address: address, Duration: time.Minute, wake: make(chan struct{}, 1), interrupt: make(chan struct{}, 1), Send: Speak}
}

// A deliberate click takes priority over the automatic update queue.
func (a *Announcer) Present(n Announcement) {
	a.present(n, true)
}

// Earthquake reports can take focus immediately without racing another map timer.
func (a *Announcer) PresentUpdate(n Announcement) {
	a.present(n, false)
}
func (a *Announcer) present(n Announcement, clicked bool) {
	a.mu.Lock()
	running := a.active != nil && time.Now().Before(a.active.Expires)
	if clicked {
		n.ID += "|click|" + strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	q := []Announcement{n}
	for _, v := range a.queue {
		if v.ISO != n.ISO {
			q = append(q, v)
		}
	}
	a.queue = q
	a.mu.Unlock()
	if running {
		select {
		case a.interrupt <- struct{}{}:
		default:
		}
	}
	select {
	case a.wake <- struct{}{}:
	default:
	}
}
func (a *Announcer) CancelKey(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	q := a.queue[:0]
	for _, n := range a.queue {
		if n.ISO != key {
			q = append(q, n)
		}
	}
	a.queue = q
	if a.active != nil && a.active.ISO == key {
		a.active = nil
		select {
		case a.interrupt <- struct{}{}:
		default:
		}
	}
}

// One pending item per prefecture: newer reports supersede queued older ones.
func (a *Announcer) Enqueue(n Announcement) {
	a.mu.Lock()
	if a.active != nil && a.active.ID == n.ID {
		a.mu.Unlock()
		return
	}
	for i, q := range a.queue {
		if q.ISO == n.ISO {
			a.queue[i] = n
			a.mu.Unlock()
			return
		}
	}
	a.queue = append(a.queue, n)
	a.mu.Unlock()
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// EEW revisions are time-critical and each report number has its own speech.
// Keep every revision, ahead of routine updates, and end the current display
// hold so the next report reaches Bouyomi-chan without a minute of delay.
func (a *Announcer) EnqueueEEW(n Announcement) {
	a.mu.Lock()
	if a.active != nil && a.active.ID == n.ID {
		a.mu.Unlock()
		return
	}
	for _, pending := range a.queue {
		if pending.ID == n.ID {
			a.mu.Unlock()
			return
		}
	}
	i := 0
	for i < len(a.queue) && a.queue[i].Kind == "eew-speech" {
		i++
	}
	a.queue = append(a.queue, Announcement{})
	copy(a.queue[i+1:], a.queue[i:])
	a.queue[i] = n
	running := a.active != nil
	a.mu.Unlock()
	if running {
		select {
		case a.interrupt <- struct{}{}:
		default:
		}
	}
	select {
	case a.wake <- struct{}{}:
	default:
	}
}
func (a *Announcer) State() AnnouncementState {
	a.mu.Lock()
	defer a.mu.Unlock()
	var active *Announcement
	if a.active != nil && time.Now().Before(a.active.Expires) {
		copy := *a.active
		active = &copy
	}
	return AnnouncementState{active, len(a.queue), a.Address != "", a.ttsError}
}
func (a *Announcer) Run(ctx context.Context) {
	for {
		a.mu.Lock()
		if len(a.queue) == 0 {
			a.active = nil
			a.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-a.wake:
				continue
			}
		}
		n := a.queue[0]
		a.queue = a.queue[1:]
		n.Expires = time.Now().UTC().Add(a.Duration)
		a.active = &n
		a.ttsError = ""
		a.mu.Unlock()
		if a.BeforeSpeak != nil {
			if err := a.BeforeSpeak(ctx, n); err != nil {
				a.mu.Lock()
				a.ttsError = err.Error()
				a.mu.Unlock()
			}
		}
		if a.Address != "" && n.Speech != "" {
			if err := a.Send(ctx, a.Address, n.Speech); err != nil {
				a.mu.Lock()
				a.ttsError = err.Error()
				a.mu.Unlock()
			}
		}
		if n.Kind == "eew-speech" {
			// Bouyomi-chan queues accepted packets itself. Release this item
			// immediately so successive EEW reports are all submitted.
			continue
		}
		timer := time.NewTimer(time.Until(n.Expires))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		case <-a.interrupt:
			timer.Stop()
		}
	}
}

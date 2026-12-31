package doorman

import (
	"context"
	"crypto/aes"
	"crypto/sha256"
	"net"
	"net/netip"
	"sync"
	"time"
)

// Bedrock encuentra solo los servidores de la misma red: pregunta por este puerto, y por ahi
// mismo se presenta. Si esta ocupado, el servidor de Mojang usa otro cualquiera y el portero
// puede ponerse en medio.
const WifiPort = 7551

const (
	maxGuests = 64
	guestIdle = time.Minute
	sameKnock = 5 * time.Second // el juego repite el saludo hasta que le contestan
)

// Wifi pasa cada paquete tal cual entre los jugadores de la red y el servidor.
type Wifi struct {
	conn  *net.UDPConn
	knock func(name, xuid string)
	stop  context.CancelFunc

	mu     sync.Mutex
	to     *net.UDPAddr // nil hasta saber donde quedo el servidor
	guests map[netip.AddrPort]*guest
	wg     sync.WaitGroup
}

type guest struct {
	conn       *net.UDPConn
	name, xuid string // lo ultimo que dijo
	told       time.Time
}

// OpenWifi ocupa el puerto. Hay que llamarlo antes de iniciar el servidor.
func OpenWifi(port int, knock func(name, xuid string)) (*Wifi, error) {
	c, err := net.ListenUDP("udp", &net.UDPAddr{Port: port})
	if err != nil {
		return nil, err
	}
	w := &Wifi{conn: c, knock: knock, stop: func() {}, guests: map[netip.AddrPort]*guest{}}
	w.wg.Add(1)
	go w.listen()
	return w, nil
}

// Find espera a que el servidor abra su puerto; find devuelve 0 mientras no se sepa.
func (w *Wifi) Find(find func() int) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	w.mu.Lock()
	w.stop = cancel
	w.mu.Unlock()
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		defer cancel()
		for {
			if port := find(); port != 0 {
				w.mu.Lock()
				w.to = &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}
				w.mu.Unlock()
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(300 * time.Millisecond):
			}
		}
	}()
}

func (w *Wifi) Close() {
	w.conn.Close()
	w.mu.Lock()
	w.stop()
	for _, g := range w.guests {
		g.conn.Close()
	}
	w.mu.Unlock()
	w.wg.Wait()
}

func (w *Wifi) listen() {
	defer w.wg.Done()
	b := make([]byte, 65535)
	for {
		n, from, err := w.conn.ReadFromUDPAddrPort(b)
		if err != nil {
			return
		}
		g := w.guest(from)
		if g == nil {
			continue
		}
		g.conn.SetReadDeadline(time.Now().Add(guestIdle))
		g.conn.Write(b[:n])
		w.look(g, b[:n])
	}
}

// guest da a cada jugador su propia salida hacia el servidor, para saber a quien contesta.
func (w *Wifi) guest(from netip.AddrPort) *guest {
	w.mu.Lock()
	defer w.mu.Unlock()
	if g := w.guests[from]; g != nil {
		return g
	}
	if w.to == nil || len(w.guests) >= maxGuests {
		return nil
	}
	c, err := net.DialUDP("udp4", nil, w.to)
	if err != nil {
		return nil
	}
	g := &guest{conn: c}
	w.guests[from] = g
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		b := make([]byte, 65535)
		for {
			n, err := c.Read(b)
			if err != nil {
				break
			}
			w.conn.WriteToUDPAddrPort(b[:n], from)
		}
		c.Close()
		w.mu.Lock()
		delete(w.guests, from)
		w.mu.Unlock()
	}()
	return g
}

func (w *Wifi) look(g *guest, b []byte) {
	name, xuid, ok := offer(open7551(b))
	if !ok || g.name == name && g.xuid == xuid && time.Since(g.told) < sameKnock {
		return
	}
	g.name, g.xuid, g.told = name, xuid, time.Now()
	w.knock(name, xuid)
}

// La clave es fija y la misma en todos los juegos: no protege nada, solo da formato.
var wifiKey = sha256.Sum256([]byte{0xef, 0xbe, 0xad, 0xde, 0, 0, 0, 0})

// open7551 lee un paquete: 32 bytes de comprobacion y el resto en AES, bloque por bloque.
func open7551(b []byte) []byte {
	if len(b) <= 32 || len(b)%aes.BlockSize != 0 {
		return nil
	}
	block, err := aes.NewCipher(wifiKey[:])
	if err != nil {
		return nil
	}
	b = b[32:]
	out := make([]byte, len(b))
	for i := 0; i < len(b); i += aes.BlockSize {
		block.Decrypt(out[i:], b[i:])
	}
	return out
}

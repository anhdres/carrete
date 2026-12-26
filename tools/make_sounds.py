"""Synthesises the lamp switch, the film projector and the menu's sounds into web/. Run: python3 tools/make_sounds.py

The slide changes (out*.wav, in*.wav) and the fan (fan.wav) in web/ are recordings of a real projector (see NOTICE.md). This script can
also make synthetic ones; --all writes them over the recordings."""
import numpy as np, os, sys
from scipy.signal import butter, sosfilt, fftconvolve
from scipy.io import wavfile
SR = 44100
DEST = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "web")
rng = np.random.default_rng(35)

def band(x, lo, hi, order=2):
    return sosfilt(butter(order, [lo, hi], "band", fs=SR, output="sos"), x)

# What a real Rollei P350A does during one change, measured from a recording: when each
# part strikes, how loud it is, its main resonances, and its level in eight bands.
EDGES = [60, 150, 300, 600, 1200, 2400, 4800, 9600, 16000]
CLICK = ([469, 727, 1219, 1289, 1641, 2485, 3164, 6071], .012, [-58,-51,-44,-45,-40,-40,-39,-43])
TOOTH = ([820, 1453, 1688, 1781, 3938, 7501, 9446], .010, [-68,-66,-56,-41,-39,-39,-36,-45])
GRAB  = ([938, 1336, 1477, 1899, 1969, 3422, 7946], .012, [-61,-61,-54,-44,-36,-41,-39,-49])
STEP  = ([586, 1125, 1219, 1594, 1805, 1922, 3680], .016, [-53,-49,-47,-36,-35,-38,-40,-49])
KNOCK = ([164, 820, 984, 1781, 1313], .016, [-54,-48,-49,-39,-42,-46,-46,-52])
LATCH = ([445, 938, 1149, 1617, 1758, 1946], .014, [-57,-53,-47,-42,-41,-47,-45,-50])
THUNK = ([234, 727, 820, 961, 1125, 1453, 1664, 1969], .021, [-57,-39,-39,-29,-34,-39,-46,-53])
SNAP  = ([445, 1500, 1641, 1711, 2532, 3633, 6352], .010, [-56,-55,-45,-45,-39,-37,-38,-36])
OUT = [(0, CLICK, 0), (.225, STEP, -14), (.245, KNOCK, -12),
       (.390, TOOTH, 0), (.412, TOOTH, -3), (.437, GRAB, 0), (.462, GRAB, -1), (.484, TOOTH, -5), (.505, GRAB, -8),
       (.585, STEP, 0), (.612, STEP, -3), (.655, KNOCK, 0), (.727, LATCH, 0), (.750, LATCH, -4)]
IN_AT = .83                                   # the second file starts here; the slide then slides in
IN = [(1.015, THUNK, 0), (1.034, KNOCK, -8), (1.395, SNAP, 0), (1.412, SNAP, -6)]

WIN = np.blackman(2048)
def levels(x):
    p = np.abs(np.fft.rfft(x * WIN) / 2048 * 2)**2; f = np.fft.rfftfreq(2048, 1/SR)
    return np.array([10*np.log10(p[(f >= a) & (f < b)].sum() + 1e-12) for a, b in zip(EDGES, EDGES[1:])])

def strike(part, var):
    """Decaying resonances plus contact noise, equalised to the measured band levels."""
    modes, dec, want = part
    n = 4096; t = np.arange(n)/SR; y = np.zeros(n)
    for f in modes:
        y += rng.uniform(.6, 1.1)*np.sin(2*np.pi*f*rng.uniform(1-var, 1+var)*t + rng.uniform(0, 6.28))*np.exp(-t/(dec*rng.uniform(.8, 1.2)*(900/max(f, 900))**.3))
    y = y/np.abs(y).max() + .5*rng.standard_normal(n)*np.exp(-t/(dec*.45)) + .05*rng.standard_normal(n)*np.exp(-t/(dec*2.2))
    y *= (1 - np.exp(-t/.0003))*np.minimum(1, (n - np.arange(n))/400)
    c = np.sqrt(np.array(EDGES[:-1])*np.array(EDGES[1:])); fr = np.fft.rfftfreq(2*n, 1/SR)
    for _ in range(6):
        have = levels(np.concatenate([np.zeros(900), y])[:2048])
        g = np.interp(np.log(np.maximum(fr, 20)), np.log(c), np.array(want) - have)
        y = np.fft.irfft(np.fft.rfft(y, 2*n)*10**(np.clip(g, -30, 30)/20), 2*n)[:n]
    return y

def put(buf, t, s, g=1.0):
    i = int(t * SR); m = min(len(s), len(buf) - i); buf[i:i+m] += g * s[:m]

def scrape(dur, lo=1300, hi=6500):
    n = int(dur*SR); t = np.arange(n)/SR
    x = band(rng.standard_normal(n), lo, hi)
    rough = np.abs(sosfilt(butter(2, 60, fs=SR, output="sos"), rng.standard_normal(n)))
    return x/x.std()*(.4+rough/rough.max())*np.sin(np.pi*t/dur)**.7

# a hint of living room
n = int(.25*SR); t = np.arange(n)/SR
ir = sosfilt(butter(1, 3500, fs=SR, output="sos"), rng.standard_normal(n)*np.exp(-t/.04)*.025); ir[0] = 1

RECORDED = "--all" not in sys.argv             # leave the recordings in web/ alone

def save(y, name):
    k = int(.03*SR); y[-k:] *= np.linspace(1, 0, k)
    wavfile.write(os.path.join(DEST, name), SR, (y*32767).astype(np.int16))

def change(v):
    y = np.zeros(int(1.75*SR))
    for at, part, db in OUT + IN:
        put(y, max(0, at + (rng.uniform(-.004, .004) if at else 0)), strike(part, .015), 10**((db + rng.uniform(-1, 1))/20))
    put(y, .01, scrape(.21), .0035)              # slide against its guides, out and in
    put(y, IN_AT, scrape(.16), .004)
    y = fftconvolve(y, ir)[:len(y)]
    y = np.tanh(1.5*y/np.abs(y).max()); y *= .92/np.abs(y).max()
    cut = int(IN_AT*SR)
    if not RECORDED: save(y[:cut].copy(), f"out{v}.wav"); save(y[cut:].copy(), f"in{v}.wav")

for v in range(1, 4): change(v)

# lamp switch
y = np.zeros(int(.4*SR)); put(y, 0, strike(KNOCK, .03)); put(y, .03, strike(CLICK, .03), .7)
y = fftconvolve(y, ir)[:len(y)]; save(y/np.abs(y).max()*.6, "switch.wav")

# radial fan: a loop whose every component is periodic, so there is no seam
N = 8*SR; f = np.fft.rfftfreq(N, 1/SR)
def shaped(gain):
    s = gain(f)*np.exp(2j*np.pi*rng.random(len(f))); s[0] = 0
    x = np.fft.irfft(s, N); return x/x.std()
air = shaped(lambda f: 1/(1+(f/420)**1.5) * (f/(f+70)) * (1+1.6*np.exp(-((f-950)/260)**2) + .5*np.exp(-((f-2300)/700)**2)))
slow = shaped(lambda f: (f > 0)*(f < 3)*1.0)
t = np.arange(N)/SR
hum = sum(a*np.sin(2*np.pi*h*t+p) for h, a, p in [(50,.35,0),(100,1,.4),(150,.2,1),(200,.45,2),(300,.22,.7),(400,.1,1.4)])
blade = np.sin(2*np.pi*564*t + .8*np.sin(2*np.pi*.5*t))*(1+.2*slow) + .4*np.sin(2*np.pi*1128*t)
tick = .5+.5*np.sin(2*np.pi*47*t)          # slightly dry bearing
y = air*(1+.05*slow) + .42*hum + .13*blade + .16*shaped(lambda f: np.exp(-((f-3200)/900)**2))*tick**4
if not RECORDED: wavfile.write(os.path.join(DEST, "fan.wav"), SR, (y/np.abs(y).max()*.7*32767).astype(np.int16))

def shaped_n(n):
    f = np.fft.rfftfreq(n, 1/SR); a = np.exp(-((f-1400)/1300)**2)*np.exp(2j*np.pi*rng.random(len(f))); a[0] = 0
    x = np.fft.irfft(a, n); return x/x.std()

# 8mm projector: the claw pulls the film down 18 times a second. Four seconds, no seam.
N = 4*SR; y = np.zeros(N + 4096)
for k in range(72):
    at = int((k + .5)*N/72 + rng.uniform(-25, 25)); loud = rng.uniform(.75, 1.1)
    y[at:at+4096] += loud*strike(([310, 640, 1180, 2100, 3300], .006, [-60,-52,-46,-41,-42,-46,-50,-60]), .03)
    at += int(.021*SR); y[at:at+4096] += .45*loud*strike(([900, 1700, 2900], .004, [-66,-60,-54,-46,-44,-46,-50,-60]), .03) if at + 4096 < len(y) else 0
y[:4096] += y[N:]; y = y[:N]/np.abs(y).max()
t = np.arange(N)/SR
y += .05*np.sin(2*np.pi*90*t) + .05*np.sin(2*np.pi*180*t+1) + .012*shaped_n(N)*(1+.4*np.sin(2*np.pi*18*t))
wavfile.write(os.path.join(DEST, "film.wav"), SR, (y/np.abs(y).max()*.8*32767).astype(np.int16))

# In the menu, very low. A slide laid on the light table: one corner touches, then the whole mount.
def finish(y, name, peak):
    y = sosfilt(butter(1, 5200, fs=SR, output="sos"), fftconvolve(y, ir)[:len(y)]); save(y/np.abs(y).max()*peak, name)
CARD = ([780, 1240, 1910, 2650, 3700], .006, [-72,-62,-52,-45,-44,-47,-54,-66])
for v in range(1, 5):
    y = np.zeros(int(.2*SR)); at = rng.uniform(.014, .034)
    put(y, .001, strike(CARD, .12), rng.uniform(.3, .5)); put(y, .001 + at, strike(CARD, .12))
    put(y, .001 + at, scrape(rng.uniform(.03, .05), 900, 4200), .0012)
    finish(y, f"tap{v}.wav", .8)

# A box: the clasp of its lid gives way, the lid falls open and touches the table, and the carrete slides out.
CLASP = ([1150, 1840, 2900], .005, [-74,-66,-58,-50,-46,-47,-54,-66])
LID = ([185, 310, 540, 870, 1350], .017, [-50,-43,-41,-44,-50,-57,-66,-76])
for v in range(1, 3):
    y = np.zeros(int(.62*SR)); land = .215 + rng.uniform(-.008, .008)
    put(y, .001, strike(CLASP, .08), .8); put(y, land, strike(LID, .06)); put(y, land + rng.uniform(.035, .05), strike(LID, .08), .3)
    put(y, .19, scrape(.22, 700, 3000), .0022); put(y, .41, strike(CARD, .1), .4)
    finish(y, f"box{v}.wav", .8)

if not RECORDED:
    for v in (4, 5): change(v)                 # last, so that the other sounds come out as they are

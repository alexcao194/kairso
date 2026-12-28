import type { Modules } from "../../dict";

const messages: Modules["festive"] = {
  festive: {
    sweepHint: {
      winter: "Seret untuk menyekop salju", christmas: "Seret untuk menyekop salju", summer: "Seret untuk menggali pasir",
      autumn: "Seret untuk menyapu daun", spring: "Seret untuk menyapu kelopak bunga", tet: "Seret untuk menyapu kertas petasan",
      newyear: "Seret untuk menyapu konfeti", valentine: "Seret untuk menyapu hati", womensday: "Seret untuk menyapu kelopak bunga",
      midautumn: "Seret untuk menyapu bunga", halloween: "Seret untuk menyapu permen",
    },
    settings: "Efek & musik",
    localNote: "Pengaturan ini hanya disimpan di browser ini.",
    effects: "Efek musiman",
    effectsLabel: "Tampilkan efek musiman",
    today: (name: string) => `Tema hari ini: ${name}`,
    density: "Jumlah partikel",
    densities: { low: "Sedikit", medium: "Sedang", high: "Banyak", max: "Sangat banyak" },
    reducedMotion: "Perangkat Anda meminta pengurangan gerakan, jadi partikel dinonaktifkan; ilustrasi tetap tampil.",
    music: "Musik latar",
    musicLabel: "Putar musik latar",
    volume: "Volume",
    playlist: "Playlist untuk tema ini",
    recording: "Rekaman",
    source: "sumber",
    synthNote: "Disintesis di browser",
    themeName: {
      newyear: "Tahun Baru", tet: "Tahun Baru Imlek", valentine: "Hari Valentine", womensday: "Hari Perempuan",
      midautumn: "Festival Pertengahan Musim Gugur", halloween: "Halloween", christmas: "Natal",
      spring: "Musim semi", summer: "Musim panas", autumn: "Musim gugur", winter: "Musim dingin",
    },
    musicOn: "Putar musik latar",
    musicPlay: "Putar musik",
    musicPlaying: "Sedang diputar",
    musicOff: "Hentikan musik latar",
    nowPlaying: (title: string, composer: string) => `Sedang diputar: ${title} — ${composer}`,
    greeting: {
      newyear: "Selamat Tahun Baru",
      tet: "Selamat Tahun Baru Imlek",
      valentine: "Selamat Hari Valentine",
      womensday: "Selamat Hari Perempuan Internasional",
      midautumn: "Selamat Festival Pertengahan Musim Gugur",
      halloween: "Selamat Halloween",
      christmas: "Selamat Natal",
    },
  },
};
export default messages;

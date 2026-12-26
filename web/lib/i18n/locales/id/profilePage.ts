import type { Modules } from "../../dict";

const messages: Modules["profilePage"] = {
  profilePage: {
    title: "Profil",
    pay: "Gaji & bank",
    viewOf: (n: string) => `Lihat profil ${n}`,
    info: "Informasi pribadi",
    menu: "Akun dan pengaturan",
    notFound: "Anggota tidak ditemukan",
    notFoundDesc: "Orang ini tidak ada di workspace saat ini.",
    copyAccount: (n: string) => `Salin nomor rekening ${n}`,
    accountCopied: "Nomor rekening disalin",
    push: "Notifikasi push",
  },
};

export default messages;

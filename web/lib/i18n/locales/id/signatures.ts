import type { Modules } from "../../dict";

const messages: Modules["signatures"] = {
  docSign: {
    title: "Tanda tangan",
    printHint: "(Tanda tangan & nama lengkap)",
    preparer: "Dibuat oleh",
    controller: "Diperiksa oleh",
    unsigned: "Belum ditandatangani",
    sign: "Tanda tangani",
    unsign: "Hapus tanda tangan",
    signedOk: "Sudah ditandatangani",
    unsignedOk: "Tanda tangan dihapus",
    unsignConfirm: "Hapus tanda tangan ini?",
    unsignDesc: "Nama dan cap tanggal untuk peran ini akan hilang dari dokumen. Anda bisa menandatangani lagi nanti.",
    signedOn: (date: string) => `Ditandatangani ${date}`,
    quoteHint: "Nama pembuat dan cap tanggal dicetak di akhir PDF.",
    onlyRecorder: "Hanya notulis (pembuat atau notulis yang tercantum) yang bisa menandatangani.",
    onlyHolder: "Hanya pemilik workspace yang bisa menandatangani.",
    onlyManager: "Anda tidak diizinkan menandatangani dalam peran ini.",
  },
};
export default messages;

import type { Modules } from "../../dict";

const messages: Modules["signatures"] = {
  docSign: {
    title: "साइन",
    printHint: "(साइन और पूरा नाम)",
    preparer: "तैयारकर्ता",
    controller: "रिव्यूअर",
    unsigned: "साइन नहीं किया",
    sign: "साइन करें",
    unsign: "साइन हटाएँ",
    signedOk: "साइन हो गया",
    unsignedOk: "साइन हटा दिया गया",
    unsignConfirm: "यह साइन हटाएँ?",
    unsignDesc: "डॉक्यूमेंट से इस रोल का नाम और तारीख की मुहर हट जाएगी। आप बाद में फिर साइन कर सकते हैं।",
    signedOn: (date: string) => `${date} को साइन किया`,
    quoteHint: "तैयारकर्ता का नाम और तारीख की मुहर PDF के अंत में छपती है।",
    onlyRecorder: "सिर्फ़ मिनट्स लिखने वाले (बनाने वाले या लिस्ट में शामिल लोग) साइन कर सकते हैं।",
    onlyHolder: "सिर्फ़ वर्कस्पेस के ओनर साइन कर सकते हैं।",
    onlyManager: "आपको इस रोल में साइन करने की अनुमति नहीं है।",
  },
};
export default messages;

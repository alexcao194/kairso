import type { Modules } from "../../dict";

const messages: Modules["festive"] = {
  festive: {
    sweepHint: {
      winter: "बर्फ़ हटाने के लिए खींचें", christmas: "बर्फ़ हटाने के लिए खींचें", summer: "रेत खोदने के लिए खींचें",
      autumn: "पत्ते बुहारने के लिए खींचें", spring: "पंखुड़ियाँ बुहारने के लिए खींचें", tet: "पटाखों का काग़ज़ बुहारने के लिए खींचें",
      newyear: "कंफ़ेटी बुहारने के लिए खींचें", valentine: "दिल बुहारने के लिए खींचें", womensday: "पंखुड़ियाँ बुहारने के लिए खींचें",
      midautumn: "फूल बुहारने के लिए खींचें", halloween: "कैंडी बुहारने के लिए खींचें",
    },
    settings: "इफ़ेक्ट और संगीत",
    localNote: "ये सेटिंग्स सिर्फ़ इस ब्राउज़र में सेव होती हैं।",
    effects: "मौसमी इफ़ेक्ट",
    effectsLabel: "मौसमी इफ़ेक्ट दिखाएँ",
    today: (name: string) => `आज की थीम: ${name}`,
    density: "कणों की संख्या",
    densities: { low: "कम", medium: "मध्यम", high: "ज़्यादा", max: "बहुत ज़्यादा" },
    reducedMotion: "आपके डिवाइस में कम मोशन की सेटिंग है, इसलिए कण बंद हैं; चित्र फिर भी दिखते हैं।",
    music: "बैकग्राउंड संगीत",
    musicLabel: "बैकग्राउंड संगीत चलाएँ",
    volume: "वॉल्यूम",
    playlist: "इस थीम की प्लेलिस्ट",
    recording: "रिकॉर्डिंग",
    source: "स्रोत",
    synthNote: "ब्राउज़र में सिंथेसाइज़ किया गया",
    themeName: {
      newyear: "नया साल", tet: "चंद्र नववर्ष (टेट)", valentine: "वैलेंटाइन डे", womensday: "महिला दिवस",
      midautumn: "मध्य-शरद उत्सव", halloween: "हैलोवीन", christmas: "क्रिसमस",
      spring: "वसंत", summer: "गर्मी", autumn: "पतझड़", winter: "सर्दी",
    },
    musicOn: "बैकग्राउंड संगीत चलाएँ",
    musicPlay: "संगीत चलाएँ",
    musicPlaying: "चल रहा है",
    musicOff: "बैकग्राउंड संगीत बंद करें",
    nowPlaying: (title: string, composer: string) => `अभी चल रहा है: ${title} — ${composer}`,
    greeting: {
      newyear: "नया साल मुबारक",
      tet: "चंद्र नववर्ष (टेट) की शुभकामनाएँ",
      valentine: "वैलेंटाइन डे मुबारक",
      womensday: "अंतरराष्ट्रीय महिला दिवस की शुभकामनाएँ",
      midautumn: "मध्य-शरद उत्सव की शुभकामनाएँ",
      halloween: "हैप्पी हैलोवीन",
      christmas: "मेरी क्रिसमस",
    },
  },
};
export default messages;

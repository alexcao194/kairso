import type { Modules } from "../../dict";

const messages: Modules["profilePage"] = {
  profilePage: {
    title: "प्रोफ़ाइल",
    pay: "वेतन और बैंक",
    viewOf: (n: string) => `${n} की प्रोफ़ाइल देखें`,
    info: "निजी जानकारी",
    menu: "खाता और सेटिंग",
    notFound: "सदस्य नहीं मिला",
    notFoundDesc: "यह व्यक्ति मौजूदा वर्कस्पेस में नहीं है।",
    copyAccount: (n: string) => `खाता नंबर ${n} कॉपी करें`,
    accountCopied: "खाता नंबर कॉपी हो गया",
    push: "पुश नोटिफ़िकेशन",
  },
};

export default messages;

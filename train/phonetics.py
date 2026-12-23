"""Dictionary entries with real pronunciations, for the phonetic evaluation
set only. Training draws made-up syllables (textsrc.phonetic_line) and never
these."""

EN = """Alzheimer's ˈæltsˌhaɪməz ˈɑːltsˌhaɪmərz|abandon əˈbændən əˈbændən|apple ˈæpəl ˈæpəl|thank θæŋk θæŋk|bird bɜːd bɝːd
water ˈwɔːtə ˈwɑːɾɚ|schedule ˈʃedjuːl ˈskedʒuːl|leisure ˈleʒə ˈliːʒɚ|tomato təˈmɑːtəʊ təˈmeɪtoʊ|garage ˈgærɑːʒ gəˈrɑːʒ
through θruː θruː|thought θɔːt θɑːt|although ɔːlˈðəʊ ɑːlˈðoʊ|courage ˈkʌrɪdʒ ˈkɝːɪdʒ|church tʃɜːtʃ tʃɝːtʃ
language ˈlæŋgwɪdʒ ˈlæŋgwɪdʒ|dictionary ˈdɪkʃənri ˈdɪkʃəneri|pronunciation prəˌnʌnsiˈeɪʃən prəˌnʌnsiˈeɪʃən
photograph ˈfəʊtəgrɑːf ˈfoʊtəgræf|photography fəˈtɒgrəfi fəˈtɑːgrəfi|comfortable ˈkʌmftəbəl ˈkʌmfɚtəbəl
vegetable ˈvedʒtəbəl ˈvedʒtəbəl|beautiful ˈbjuːtɪfəl ˈbjuːtɪfəl|international ˌɪntəˈnæʃənəl ˌɪntɚˈnæʃənəl
university ˌjuːnɪˈvɜːsəti ˌjuːnəˈvɝːsəti|hour aʊəʳ aʊr|fire faɪəʳ faɪr|poor pʊəʳ pʊr|hair heəʳ her|near nɪəʳ nɪr
book bʊk bʊk|food fuːd fuːd|dog dɒg dɔːg|hot hɒt hɑːt|law lɔː lɑː|cup kʌp kʌp|boy bɔɪ bɔɪ|house haʊs haʊs
measure ˈmeʒə ˈmeʒɚ|knowledge ˈnɒlɪdʒ ˈnɑːlɪdʒ|enough ɪˈnʌf ɪˈnʌf|island ˈaɪlənd ˈaɪlənd|queue kjuː kjuː
butter ˈbʌtə ˈbʌɾɚ|button ˈbʌtᵊn ˈbʌʔn|little ˈlɪtᵊl ˈlɪɾɫ|nurse nɜːs nɝs|world wɜːld wɝld|red ɹɛd ɹɛd|ago əˈgəʊ əˈgoʊ
psychology saɪˈkɒlədʒi saɪˈkɑːlədʒi|environment ɪnˈvaɪrənmənt ɪnˈvaɪrənmənt|necessary ˈnesəsəri ˈnesəseri"""

FR = """rue ʁy|feuille fœj|huit ɥit|peu pø|chat ʃa|fromage fʁɔmaʒ|jeune ʒœn|école ekɔl
heureux øʁø|lune lyn|chaise ʃɛz|fille fij|nuit nɥi|rouge ʁuʒ"""
DE = """Straße ˈʃtʁaːsə|schön ʃøːn|Mädchen ˈmɛːtçən|Buch buːx|fünf fʏnf|Küche ˈkʏçə|Zeit tsaɪt|Kinder ˈkɪndɐ|Apfel ˈapfəl
Vogel ˈfoːgəl|müde ˈmyːdə|Löffel ˈlœfəl|Sprache ˈʃpʁaːxə|Wasser ˈvasɐ"""
ES = """perro ˈpero|pero ˈpeɾo|niño ˈniɲo|lluvia ˈʎuβja|agua ˈaɣwa|chico ˈtʃiko|caza ˈkaθa|calle ˈkaʎe|jamón xaˈmon"""

GLOSSES = "阿尔茨海默病 放弃，抛弃 苹果 感谢 水；水域 时间表 空闲时间 番茄 车库 语言 词典 发音 照片 舒适的 蔬菜 美丽的 大学 测量 知识 环境".split()


def _entries(text):
    return [e.split() for e in text.replace("\n", "|").split("|")]


def lines(lang):
    """The entry lines of one language's pages. zh is an English and Chinese
    dictionary, a gloss under each entry."""
    if lang in ("en", "zh"):
        out = []
        for i, (word, uk, us) in enumerate(_entries(EN)):
            out.append([f"{word} /{uk}/", f"BrE /{uk}/ AmE /{us}/", f"UK [{uk}] US [{us}]", f"{word} {uk}, {us}"][i % 4])
            if lang == "zh":
                out.append(GLOSSES[i % len(GLOSSES)])
        return out
    return [f"{word} [{said}]" if i % 2 else f"{word} /{said}/" for i, (word, said) in enumerate(_entries({"fr": FR, "de": DE, "es": ES}[lang]))]

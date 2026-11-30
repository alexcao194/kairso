import java.awt.Font;
import java.awt.font.FontRenderContext;
import java.awt.font.GlyphVector;
import java.awt.geom.AffineTransform;
import java.awt.geom.PathIterator;
import java.io.File;
import java.util.Locale;

/**
 * Prints the outline of icon-font glyphs as SVG path data in a 24x24 box, one
 * "name<TAB>path" line per argument. Used by gen_solar_icons.py (no font tooling needed,
 * only a JDK). Usage: java SolarExtract.java font.ttf name=0xe900 ...
 */
public class SolarExtract {
    public static void main(String[] args) throws Exception {
        Font font = Font.createFont(Font.TRUETYPE_FONT, new File(args[0])).deriveFont(24f);
        FontRenderContext frc = new FontRenderContext(new AffineTransform(), true, true);
        float ascent = font.getLineMetrics("x", frc).getAscent();
        for (int i = 1; i < args.length; i++) {
            String[] kv = args[i].split("=");
            String text = new String(Character.toChars(Integer.decode(kv[1])));
            GlyphVector gv = font.createGlyphVector(frc, text);
            PathIterator it = gv.getOutline(0, ascent).getPathIterator(null);
            StringBuilder d = new StringBuilder();
            double[] c = new double[6];
            while (!it.isDone()) {
                switch (it.currentSegment(c)) {
                    case PathIterator.SEG_MOVETO -> d.append('M').append(f(c[0])).append(',').append(f(c[1]));
                    case PathIterator.SEG_LINETO -> d.append('L').append(f(c[0])).append(',').append(f(c[1]));
                    case PathIterator.SEG_QUADTO -> d.append('Q').append(f(c[0])).append(',').append(f(c[1])).append(' ').append(f(c[2])).append(',').append(f(c[3]));
                    case PathIterator.SEG_CUBICTO -> d.append('C').append(f(c[0])).append(',').append(f(c[1])).append(' ').append(f(c[2])).append(',').append(f(c[3])).append(' ').append(f(c[4])).append(',').append(f(c[5]));
                    case PathIterator.SEG_CLOSE -> d.append('Z');
                }
                it.next();
            }
            System.out.println(kv[0] + "\t" + d);
        }
    }

    private static String f(double v) {
        String s = String.format(Locale.ROOT, "%.3f", v);
        s = s.replaceAll("0+$", "").replaceAll("\\.$", "");
        return s.equals("-0") ? "0" : s;
    }
}

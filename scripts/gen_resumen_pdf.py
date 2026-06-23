#!/usr/bin/env python3
"""Genera el resumen ejecutivo de las mejoras de QATES (sesion v0.3.0)."""

from reportlab.lib.pagesizes import A4
from reportlab.lib.units import mm
from reportlab.lib import colors
from reportlab.lib.styles import getSampleStyleSheet, ParagraphStyle
from reportlab.lib.enums import TA_LEFT
from reportlab.platypus import (
    SimpleDocTemplate, Paragraph, Spacer, Table, TableStyle,
    HRFlowable, ListFlowable, ListItem, KeepTogether,
)

# ---- Paleta ----
INK = colors.HexColor("#1c2733")
MUTED = colors.HexColor("#5b6b7b")
TEAL = colors.HexColor("#0f6e56")
TEAL_BG = colors.HexColor("#e1f5ee")
BLUE = colors.HexColor("#185fa5")
BLUE_BG = colors.HexColor("#e6f1fb")
CODE_BG = colors.HexColor("#f1efe8")
LINE = colors.HexColor("#dde4ea")
WARN_BG = colors.HexColor("#faeeda")
WARN_INK = colors.HexColor("#854f0b")
GREEN_BG = colors.HexColor("#eaf3de")
GREEN_INK = colors.HexColor("#3b6d11")

styles = getSampleStyleSheet()

H1 = ParagraphStyle("H1", parent=styles["Title"], fontName="Helvetica-Bold",
                    fontSize=24, textColor=INK, spaceAfter=2, alignment=TA_LEFT, leading=28)
SUB = ParagraphStyle("Sub", parent=styles["Normal"], fontName="Helvetica",
                     fontSize=11, textColor=MUTED, spaceAfter=4, leading=15)
H2 = ParagraphStyle("H2", parent=styles["Heading2"], fontName="Helvetica-Bold",
                    fontSize=13.5, textColor=INK, spaceBefore=14, spaceAfter=4, leading=17)
BODY = ParagraphStyle("Body", parent=styles["Normal"], fontName="Helvetica",
                      fontSize=10, textColor=INK, leading=14.5, spaceAfter=4)
SMALL = ParagraphStyle("Small", parent=styles["Normal"], fontName="Helvetica",
                       fontSize=8.5, textColor=MUTED, leading=12)
ITEM = ParagraphStyle("Item", parent=styles["Normal"], fontName="Helvetica",
                      fontSize=9.5, textColor=INK, leading=13.5, spaceAfter=2)
TAGTXT = ParagraphStyle("TagTxt", parent=styles["Normal"], fontName="Helvetica-Bold",
                        fontSize=8.5, textColor=colors.white, alignment=1, leading=11)


def section(title, tag, tag_color, items):
    """Una seccion: titulo + chip de estado + bullets."""
    chip = Table([[Paragraph(tag, TAGTXT)]], colWidths=[24 * mm], rowHeights=[6 * mm])
    chip.setStyle(TableStyle([
        ("BACKGROUND", (0, 0), (-1, -1), tag_color),
        ("VALIGN", (0, 0), (-1, -1), "MIDDLE"),
        ("ROUNDEDCORNERS", [8, 8, 8, 8]),
    ]))
    title_p = Paragraph(title, ParagraphStyle("SecTitle", parent=H2, spaceBefore=0, spaceAfter=0))
    header = Table([[title_p, chip]], colWidths=[126 * mm, 24 * mm])
    header.setStyle(TableStyle([
        ("VALIGN", (0, 0), (-1, -1), "MIDDLE"),
        ("LEFTPADDING", (0, 0), (-1, -1), 0),
        ("RIGHTPADDING", (0, 0), (-1, -1), 0),
        ("TOPPADDING", (0, 0), (-1, -1), 0),
        ("BOTTOMPADDING", (0, 0), (-1, -1), 3),
        ("ALIGN", (1, 0), (1, 0), "RIGHT"),
    ]))
    bullets = ListFlowable(
        [ListItem(Paragraph(t, ITEM), leftIndent=6, value="•") for t in items],
        bulletType="bullet",
    )
    return KeepTogether([header, HRFlowable(width="100%", thickness=0.5, color=LINE,
                                            spaceBefore=1, spaceAfter=5), bullets])


def callout(text, bg, ink):
    p = Paragraph(text, ParagraphStyle("Callout", parent=BODY, textColor=ink, spaceAfter=0, fontSize=9.5))
    t = Table([[p]], colWidths=[150 * mm])
    t.setStyle(TableStyle([
        ("BACKGROUND", (0, 0), (-1, -1), bg),
        ("LEFTPADDING", (0, 0), (-1, -1), 12),
        ("RIGHTPADDING", (0, 0), (-1, -1), 12),
        ("TOPPADDING", (0, 0), (-1, -1), 9),
        ("BOTTOMPADDING", (0, 0), (-1, -1), 9),
        ("ROUNDEDCORNERS", [6, 6, 6, 6]),
    ]))
    return t


def build(path):
    doc = SimpleDocTemplate(
        path, pagesize=A4,
        leftMargin=30 * mm, rightMargin=30 * mm,
        topMargin=20 * mm, bottomMargin=18 * mm,
        title="QATES - Resumen de mejoras v0.3.0",
        author="Facundo Pasqua",
    )
    s = []

    # --- Encabezado ---
    s.append(Paragraph("QATES &mdash; resumen de mejoras", H1))
    s.append(Paragraph("Sesi&oacute;n del 11 jun 2026 &middot; camino a la release v0.3.0", SUB))
    s.append(Spacer(1, 4))
    s.append(HRFlowable(width="100%", thickness=1, color=LINE, spaceAfter=8))
    s.append(Paragraph(
        "Auditor&iacute;a completa del repo y ejecuci&oacute;n de cuatro frentes de mejora "
        "m&aacute;s un dashboard de m&eacute;tricas. Resumen de lo que entr&oacute;:", BODY))

    # --- Seccion 1: bugs ---
    s.append(section(
        "1. Bugs reales eliminados", "RESUELTO", TEAL,
        [
            "<b>Drift de assets:</b> 6 skills de memoria estaban desincronizados entre "
            "<font face='Courier'>skills/</font> y el espejo embebido. Sincronizados + "
            "nuevo gate de CI <font face='Courier'>assets-sync</font> que impide que vuelva a pasar.",
            "<b>Preset incompleto:</b> <font face='Courier'>risk-matrix-gen</font> faltaba en el "
            "preset Acceleration aunque los workflows lo usan. Agregado (38 &rarr; 39 skills).",
        ]))

    # --- Seccion 2: prompts ---
    s.append(section(
        "2. Modernizaci&oacute;n de prompts", "RESUELTO", TEAL,
        [
            "Protocolo de memoria <b>des-duplicado</b>: ~120 l&iacute;neas repetidas en los 5 "
            "agentes &rarr; una referencia al skill canon. Ahora se mantiene en 1 archivo, no en 6.",
            "Orquestador <b>reformulado</b>: las listas de prohibiciones en may&uacute;sculas "
            "(estilo 2024) pasaron a una regla de decisi&oacute;n positiva. 129 &rarr; 103 l&iacute;neas.",
            "<b>Degradaci&oacute;n arreglada</b> en Cursor / Windsurf / Gemini: ya no se les promete "
            "delegaci&oacute;n a subagentes que no pueden ejecutar.",
            "<b>Modelo por agente</b> configurable desde el registry (queda la palanca lista para tunear).",
        ]))

    # --- Seccion 3: distribucion ---
    s.append(section(
        "3. Distribuci&oacute;n y tests", "RESUELTO", TEAL,
        [
            "<b>Release automation</b>: goreleaser (5 binarios), workflow que releasea al taggear, "
            "y f&oacute;rmula de Homebrew.",
            "<b>Tests de adapters</b>: Cursor, Windsurf y Gemini ten&iacute;an cero cobertura; "
            "ahora pinean sus contratos.",
            "Validaci&oacute;n de que los <b>workflows embebidos</b> no puedan borrarse en silencio.",
        ]))

    # --- Seccion 4: plugin ---
    s.append(section(
        "4. Canal de plugin (Claude Code)", "RESUELTO", TEAL,
        [
            "QATES ahora se instala como <b>plugin</b> v&iacute;a marketplace &mdash; sin binario de Go. "
            "El propio repo es el marketplace.",
            "Comando <font face='Courier'>qates export plugin</font> + gate de CI que mantiene el "
            "plugin sincronizado con el c&oacute;digo.",
            "Esquema verificado contra la doc oficial (no de memoria).",
        ]))

    # --- Seccion 5: metricas ---
    s.append(section(
        "5. Dashboard de m&eacute;tricas de uso", "NUEVO", BLUE,
        [
            "<b>Captura opt-in</b> v&iacute;a hooks (<font face='Courier'>qates track</font>): "
            "registra delegaciones, artefactos y corridas de test en un log local, "
            "sin paths ni contenido &mdash; privacy by design.",
            "<b>Reporte HTML</b> autocontenido (<font face='Courier'>qates report --html</font>): "
            "tarjetas, gr&aacute;fico semanal y tabla por agente, sin dependencias externas.",
            "Decisi&oacute;n de dise&ntilde;o: <b>solo m&eacute;tricas medidas</b>, nunca "
            "&ldquo;horas ahorradas&rdquo; estimadas. Los hechos hablan solos.",
        ]))

    # --- Seccion 6: release prep ---
    s.append(section(
        "6. Preparaci&oacute;n de la release", "LISTO", TEAL,
        [
            "Licencia <b>MIT</b> agregada (faltaba el archivo).",
            "<b>gofmt</b> aplicado a 12 archivos + check de formato en CI.",
            "Plugin marcado <b>v0.3.0</b> y gate de CI hecho version-agnostic.",
            "Todo empaquetado en 3 commits limpios, ya en tu rama main.",
        ]))

    # --- Estado / proximos pasos ---
    s.append(Spacer(1, 6))
    s.append(callout(
        "<b>Para cerrar la release (tu parte):</b> &nbsp; 1) <font face='Courier'>git push</font> "
        "y esper&aacute; el CI en verde &nbsp;&middot;&nbsp; 2) "
        "<font face='Courier'>git tag v0.3.0 &amp;&amp; git push origin v0.3.0</font> "
        "(dispara el release) &nbsp;&middot;&nbsp; 3) crear el repo "
        "<font face='Courier'>homebrew-tap</font> + secret para habilitar el canal de brew.",
        GREEN_BG, GREEN_INK))

    s.append(Spacer(1, 8))
    s.append(callout(
        "<b>Backlog anotado</b> (sin urgencia): fallbacks de MCP en los workflows, "
        "referencias stale en 2 skills, y la fase C de m&eacute;tricas de equipo "
        "(webhook a n8n, reporte semanal a Confluence, antes/despu&eacute;s con cycle time de Jira).",
        WARN_BG, WARN_INK))

    s.append(Spacer(1, 12))
    s.append(HRFlowable(width="100%", thickness=0.5, color=LINE, spaceAfter=6))
    s.append(Paragraph(
        "Resultado: 3 canales de instalaci&oacute;n (go install, binarios, plugin), 2 bugs cerrados "
        "con sus gates, prompts modernizados y m&eacute;tricas en vivo. "
        "&nbsp; QATES v0.3.0 &middot; github.com/FacundoPasqua/Qates", SMALL))

    doc.build(s)
    print("PDF generado:", path)


if __name__ == "__main__":
    build("/Users/facupasqua/Documents/GitHub/Qates/QATES-resumen-mejoras-v0.3.0.pdf")

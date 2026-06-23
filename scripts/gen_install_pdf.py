#!/usr/bin/env python3
"""Genera la guia de instalacion de QATES via marketplace en PDF."""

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
CODE_BG = colors.HexColor("#f1efe8")
LINE = colors.HexColor("#dde4ea")
WARN_BG = colors.HexColor("#faeeda")
WARN_INK = colors.HexColor("#854f0b")

styles = getSampleStyleSheet()

H1 = ParagraphStyle("H1", parent=styles["Title"], fontName="Helvetica-Bold",
                    fontSize=24, textColor=INK, spaceAfter=2, alignment=TA_LEFT, leading=28)
SUB = ParagraphStyle("Sub", parent=styles["Normal"], fontName="Helvetica",
                     fontSize=11, textColor=MUTED, spaceAfter=4, leading=15)
H2 = ParagraphStyle("H2", parent=styles["Heading2"], fontName="Helvetica-Bold",
                    fontSize=14, textColor=INK, spaceBefore=16, spaceAfter=6, leading=18)
BODY = ParagraphStyle("Body", parent=styles["Normal"], fontName="Helvetica",
                      fontSize=10.5, textColor=INK, leading=15, spaceAfter=6)
SMALL = ParagraphStyle("Small", parent=styles["Normal"], fontName="Helvetica",
                       fontSize=9, textColor=MUTED, leading=12)
CODE = ParagraphStyle("Code", parent=styles["Normal"], fontName="Courier-Bold",
                      fontSize=11, textColor=TEAL, leading=16, leftIndent=10,
                      spaceBefore=2, spaceAfter=2)
STEPNUM = ParagraphStyle("StepNum", parent=styles["Normal"], fontName="Helvetica-Bold",
                         fontSize=13, textColor=colors.white, alignment=1, leading=22)


def code_block(cmd):
    """Caja de comando con fondo gris."""
    p = Paragraph(cmd, CODE)
    t = Table([[p]], colWidths=[150 * mm])
    t.setStyle(TableStyle([
        ("BACKGROUND", (0, 0), (-1, -1), CODE_BG),
        ("LEFTPADDING", (0, 0), (-1, -1), 10),
        ("RIGHTPADDING", (0, 0), (-1, -1), 10),
        ("TOPPADDING", (0, 0), (-1, -1), 8),
        ("BOTTOMPADDING", (0, 0), (-1, -1), 8),
        ("ROUNDEDCORNERS", [4, 4, 4, 4]),
    ]))
    return t


def step(num, title, body_flowables):
    """Un paso numerado: circulo verde + titulo + cuerpo."""
    badge = Table([[Paragraph(str(num), STEPNUM)]], colWidths=[9 * mm], rowHeights=[9 * mm])
    badge.setStyle(TableStyle([
        ("BACKGROUND", (0, 0), (-1, -1), TEAL),
        ("VALIGN", (0, 0), (-1, -1), "MIDDLE"),
        ("ROUNDEDCORNERS", [14, 14, 14, 14]),
    ]))
    title_p = Paragraph(title, ParagraphStyle("StepTitle", parent=H2, spaceBefore=0, spaceAfter=2))
    header = Table([[badge, title_p]], colWidths=[12 * mm, 138 * mm])
    header.setStyle(TableStyle([
        ("VALIGN", (0, 0), (0, 0), "TOP"),
        ("VALIGN", (1, 0), (1, 0), "MIDDLE"),
        ("LEFTPADDING", (0, 0), (-1, -1), 0),
        ("TOPPADDING", (0, 0), (-1, -1), 0),
        ("BOTTOMPADDING", (0, 0), (-1, -1), 4),
    ]))
    inner = [header]
    for fl in body_flowables:
        wrap = Table([["", fl]], colWidths=[12 * mm, 138 * mm])
        wrap.setStyle(TableStyle([
            ("LEFTPADDING", (0, 0), (-1, -1), 0),
            ("RIGHTPADDING", (0, 0), (-1, -1), 0),
            ("TOPPADDING", (0, 0), (-1, -1), 0),
            ("BOTTOMPADDING", (0, 0), (-1, -1), 0),
            ("VALIGN", (0, 0), (-1, -1), "TOP"),
        ]))
        inner.append(wrap)
    return KeepTogether(inner)


def callout(text, bg, ink):
    p = Paragraph(text, ParagraphStyle("Callout", parent=BODY, textColor=ink, spaceAfter=0))
    t = Table([[p]], colWidths=[150 * mm])
    t.setStyle(TableStyle([
        ("BACKGROUND", (0, 0), (-1, -1), bg),
        ("LEFTPADDING", (0, 0), (-1, -1), 12),
        ("RIGHTPADDING", (0, 0), (-1, -1), 12),
        ("TOPPADDING", (0, 0), (-1, -1), 10),
        ("BOTTOMPADDING", (0, 0), (-1, -1), 10),
        ("ROUNDEDCORNERS", [6, 6, 6, 6]),
    ]))
    return t


def build(path):
    doc = SimpleDocTemplate(
        path, pagesize=A4,
        leftMargin=30 * mm, rightMargin=30 * mm,
        topMargin=22 * mm, bottomMargin=20 * mm,
        title="QATES - Instalacion via Marketplace",
        author="Facundo Pasqua",
    )
    s = []

    # --- Encabezado ---
    s.append(Paragraph("QATES", H1))
    s.append(Paragraph("Gu&iacute;a de instalaci&oacute;n &mdash; plugin de Claude Code v&iacute;a marketplace",
                       SUB))
    s.append(Spacer(1, 4))
    s.append(HRFlowable(width="100%", thickness=1, color=LINE, spaceAfter=10))

    s.append(Paragraph(
        "QATES convierte Claude Code en un ecosistema de QA: agrega <b>5 agentes "
        "especializados</b> (analista, dise&ntilde;ador de casos, automatizador, "
        "reviewer y ops) m&aacute;s un set completo de skills de testing. "
        "Se instala como plugin &mdash; <b>no necesit&aacute;s ning&uacute;n binario "
        "ni toolchain de Go</b>.", BODY))

    # --- Requisitos ---
    s.append(Paragraph("Requisitos", H2))
    reqs = ListFlowable([
        ListItem(Paragraph(
            "Claude Code actualizado. Verific&aacute; con <font face='Courier'>claude --version</font> "
            "y actualiz&aacute; con <font face='Courier'>claude update</font> si hace falta.", BODY),
            leftIndent=6, value="•"),
        ListItem(Paragraph(
            "Acceso al repositorio <font face='Courier'>github.com/FacundoPasqua/Qates</font>. "
            "Si es privado, ten&eacute; configuradas tus credenciales de git/GitHub "
            "(el marketplace se clona por git).", BODY),
            leftIndent=6, value="•"),
    ], bulletType="bullet")
    s.append(reqs)

    # --- Instalacion ---
    s.append(Paragraph("Instalaci&oacute;n", H2))
    s.append(Paragraph(
        "Dos comandos, ejecutados <b>dentro de Claude Code</b> (no en la terminal):", BODY))
    s.append(Spacer(1, 4))

    s.append(step(1, "Agreg&aacute; el marketplace", [
        Paragraph("Registra el repositorio de QATES como fuente de plugins:", BODY),
        code_block("/plugin marketplace add FacundoPasqua/Qates"),
        Spacer(1, 6),
    ]))
    s.append(Spacer(1, 6))
    s.append(step(2, "Instal&aacute; el plugin", [
        Paragraph("Instala el plugin <font face='Courier'>qates</font> desde el marketplace "
                  "<font face='Courier'>qates</font>:", BODY),
        code_block("/plugin install qates@qates"),
        Spacer(1, 6),
    ]))

    # --- Verificacion ---
    s.append(Paragraph("Verificar que funcion&oacute;", H2))
    ver = ListFlowable([
        ListItem(Paragraph(
            "Ejecut&aacute; <font face='Courier'>/plugin</font> &rarr; el plugin "
            "&ldquo;qates&rdquo; debe figurar como instalado / enabled.", BODY),
            leftIndent=6, value="•"),
        ListItem(Paragraph(
            "Ejecut&aacute; <font face='Courier'>/agents</font> &rarr; ten&eacute;s que ver "
            "<font face='Courier'>qa-analyst</font>, <font face='Courier'>qa-test-designer</font>, "
            "<font face='Courier'>qa-automator</font>, <font face='Courier'>qa-reviewer</font> y "
            "<font face='Courier'>qa-ops</font>.", BODY),
            leftIndent=6, value="•"),
    ], bulletType="bullet")
    s.append(ver)

    # --- Uso ---
    s.append(Paragraph("C&oacute;mo se usa", H2))
    s.append(Paragraph(
        "No hay comandos nuevos que aprender. Ped&iacute; trabajo de QA en lenguaje natural "
        "y el orquestador rutea solo al agente correcto:", BODY))

    usage = Table([
        [Paragraph("<b>Pedido</b>", BODY), Paragraph("<b>Agente</b>", BODY)],
        [Paragraph("&ldquo;Analiz&aacute; este ticket y armame un test plan&rdquo;", BODY),
         Paragraph("<font face='Courier'>qa-analyst</font>", BODY)],
        [Paragraph("&ldquo;Dise&ntilde;&aacute; test cases para el checkout&rdquo;", BODY),
         Paragraph("<font face='Courier'>qa-test-designer</font>", BODY)],
        [Paragraph("&ldquo;Gener&aacute; tests de Playwright para este spec&rdquo;", BODY),
         Paragraph("<font face='Courier'>qa-automator</font>", BODY)],
        [Paragraph("&ldquo;Revis&aacute; este PR desde testabilidad y cobertura&rdquo;", BODY),
         Paragraph("<font face='Courier'>qa-reviewer</font>", BODY)],
        [Paragraph("&ldquo;Triage&aacute; este bug&rdquo; / &ldquo;generame smoke tests&rdquo;", BODY),
         Paragraph("<font face='Courier'>qa-ops</font>", BODY)],
    ], colWidths=[100 * mm, 50 * mm])
    usage.setStyle(TableStyle([
        ("BACKGROUND", (0, 0), (-1, 0), TEAL_BG),
        ("TEXTCOLOR", (0, 0), (-1, 0), TEAL),
        ("LINEBELOW", (0, 0), (-1, -1), 0.5, LINE),
        ("LINEBELOW", (0, 0), (-1, 0), 1, TEAL),
        ("VALIGN", (0, 0), (-1, -1), "MIDDLE"),
        ("LEFTPADDING", (0, 0), (-1, -1), 10),
        ("RIGHTPADDING", (0, 0), (-1, -1), 10),
        ("TOPPADDING", (0, 0), (-1, -1), 7),
        ("BOTTOMPADDING", (0, 0), (-1, -1), 7),
    ]))
    s.append(usage)
    s.append(Spacer(1, 6))
    s.append(Paragraph(
        "Tambi&eacute;n pod&eacute;s invocar un agente directo: "
        "&ldquo;us&aacute; qa-reviewer para revisar el diff&rdquo;.", SMALL))

    # --- Actualizar ---
    s.append(Paragraph("Actualizar a una versi&oacute;n nueva", H2))
    s.append(code_block("/plugin marketplace update qates"))
    s.append(Spacer(1, 3))
    s.append(code_block("/plugin install qates@qates"))

    # --- Nota ---
    s.append(Spacer(1, 10))
    s.append(callout(
        "<b>Nota:</b> el plugin trae el set completo de skills (no usa los presets "
        "Foundation / Acceleration del CLI) y <b>no</b> incluye los hooks de enforcement "
        "ni la autoinstalaci&oacute;n de MCPs &mdash; esos requieren el binario "
        "<font face='Courier'>qates</font> instalado aparte.",
        WARN_BG, WARN_INK))

    s.append(Spacer(1, 14))
    s.append(HRFlowable(width="100%", thickness=0.5, color=LINE, spaceAfter=6))
    s.append(Paragraph(
        "QATES v0.3.0 &middot; github.com/FacundoPasqua/Qates &middot; MIT License", SMALL))

    doc.build(s)
    print("PDF generado:", path)


if __name__ == "__main__":
    build("/Users/facupasqua/Documents/GitHub/Qates/QATES-instalacion-marketplace.pdf")

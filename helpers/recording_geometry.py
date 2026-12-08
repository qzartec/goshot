def safe_zones(workareas: list[tuple[int, int, int, int]],
               forbidden: tuple[int, int, int, int],
               gap: int = 8) -> list[tuple[int, int, int, int]]:
    left, top, right, bottom = forbidden
    left, top, right, bottom = left-gap, top-gap, right+gap, bottom+gap
    zones = []
    for x0, y0, x1, y1 in workareas:
        ix0, iy0 = max(x0, left), max(y0, top)
        ix1, iy1 = min(x1, right), min(y1, bottom)
        if ix0 >= ix1 or iy0 >= iy1:
            zones.append((x0, y0, x1, y1))
            continue
        for zone in ((x0, y0, x1, iy0), (x0, iy1, x1, y1),
                     (x0, iy0, ix0, iy1), (ix1, iy0, x1, iy1)):
            if zone[0] < zone[2] and zone[1] < zone[3]:
                zones.append(zone)
    return zones


def safe_position(zones: list[tuple[int, int, int, int]], width: int, height: int,
                  wanted_x: int, wanted_y: int) -> tuple[int, int] | None:
    positions = []
    for left, top, right, bottom in zones:
        if right-left < width or bottom-top < height:
            continue
        x = min(max(wanted_x, left), right-width)
        y = min(max(wanted_y, top), bottom-height)
        positions.append((x, y))
    if not positions:
        return None
    return min(positions, key=lambda p: (p[0]-wanted_x)**2 + (p[1]-wanted_y)**2)

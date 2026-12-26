# What Hench.dmg looks like when it opens, for dmgbuild (see build.sh). test/window/banners.py draws the pictures.
files = ['out/Hench.app']
symlinks = {'Applications': '/Applications'}
icon = 'icon.icns'
background = 'mac/dmg.png'  # takes the @2x one along
window_rect = ((240, 180), (660, 420))  # shorter than the picture: the title bar and a path bar eat some of it
icon_size, text_size = 112, 13
icon_locations = {'Hench.app': (176, 226), 'Applications': (490, 226)}

# Steganography Analysis Tool

ESSENTIAL FILES FOR STEGANOGRAPHY PROJECT
==========================================

Only 3 files are needed to run the program:

1. image.py (8.3KB)
   - The main program that does GPS and PGP extraction
   - This is what you run: python image.py -map image.jpeg

2. image.jpeg (51KB)
   - Test image with embedded GPS coordinates and PGP key
   - Use this to test the program

3. README.md (6.0KB)
   - Instructions on how to use the program
   - Required for project submission

OPTIONAL:
4. requirements_steganography.txt (211 bytes)
   - List of dependencies: Pillow and piexif
   - Use: python -m pip install -r requirements_steganography.txt

IGNORE THESE FOLDERS (from original template):
- backend/ - Not used for this project
- frontend/ - Not used for this project
- tests/ - Not used for this project

HOW TO USE:
===========

Step 1: Install dependencies
   python -m pip install Pillow piexif

Step 2: Test GPS extraction
   python image.py -map image.jpeg

Step 3: Test PGP extraction
   python image.py -steg image.jpeg

That's it! Just 3 commands to get it working.